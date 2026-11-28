package tunnel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// Reconnect timing (spec 09 §9.1 steps 6-7).
const (
	minBackoff    = 1 * time.Second
	maxBackoff    = 30 * time.Second
	stableAfter   = 60 * time.Second // a session that lived this long resets the backoff
	rejectedRetry = 60 * time.Second // after a 401: the token won't fix itself

	handshakeTimeout  = 30 * time.Second
	readHeaderTimeout = 30 * time.Second // for requests the hub sends through the tunnel
)

// ErrTokenRejected means the hub answered the tunnel request with 401.
var ErrTokenRejected = errors.New("token rejected: re-install the agent from the portal")

// DialOptions configure Dial.
type DialOptions struct {
	// RootCAs verifies the hub's certificate. nil = the system pool. The
	// agent passes the system pool plus HUB_CA_PEM (spec 11 §2.5). TLS 1.2
	// or newer; verification is never skipped.
	RootCAs *x509.CertPool

	// Proxy picks the proxy for the WebSocket handshake. nil =
	// http.ProxyFromEnvironment (HTTPS_PROXY, NO_PROXY; spec 09 §9.8).
	Proxy func(*http.Request) (*url.URL, error)

	// AllowInsecure permits http:// and ws:// URLs. Only Go tests set it.
	AllowInsecure bool

	Logger *slog.Logger // nil = discard

	// OnConnect, if set, is called each time a session is up.
	OnConnect func()
}

// Dial connects to the hub's tunnel at rawURL (https:// or wss://; a URL
// without a path gets Path), serves handler on every stream the hub opens,
// and reconnects with backoff until ctx is cancelled. It returns nil then,
// or an error at once if rawURL or the options are unusable.
//
// header must carry the agent's credentials (Authorization, HeaderClusterID)
// and HeaderAgentVersion.
func Dial(ctx context.Context, rawURL string, header http.Header, handler http.Handler, opts DialOptions) error {
	d, err := newDialer(rawURL, header, handler, opts)
	if err != nil {
		return err
	}
	d.run(ctx)
	return nil
}

type dialer struct {
	url       string
	header    http.Header
	handler   http.Handler
	client    *http.Client
	log       *slog.Logger
	onConnect func()

	minBackoff, maxBackoff, stableAfter, rejectedRetry time.Duration
}

func newDialer(rawURL string, header http.Header, handler http.Handler, opts DialOptions) (*dialer, error) {
	u, err := tunnelURL(rawURL, opts.AllowInsecure)
	if err != nil {
		return nil, err
	}
	if handler == nil {
		return nil, errors.New("tunnel: a handler is required")
	}
	proxy := opts.Proxy
	if proxy == nil {
		proxy = http.ProxyFromEnvironment
	}
	tr := &http.Transport{
		Proxy:               proxy,
		DialContext:         (&net.Dialer{Timeout: handshakeTimeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:     &tls.Config{RootCAs: opts.RootCAs, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: 10 * time.Second,
		ForceAttemptHTTP2:   false, // the WebSocket upgrade needs HTTP/1.1
	}
	onConnect := opts.OnConnect
	if onConnect == nil {
		onConnect = func() {}
	}
	return &dialer{
		url:     u,
		header:  header.Clone(),
		handler: handler,
		client: &http.Client{
			Transport: tr,
			// The tunnel route never redirects; following one could leave
			// HTTPS or send the token elsewhere.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		log:           orDiscard(opts.Logger),
		onConnect:     onConnect,
		minBackoff:    minBackoff,
		maxBackoff:    maxBackoff,
		stableAfter:   stableAfter,
		rejectedRetry: rejectedRetry,
	}, nil
}

// tunnelURL turns an https/wss (or, if allowed, http/ws) URL into the
// WebSocket URL to dial.
func tunnelURL(raw string, allowInsecure bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("tunnel: %q must be an absolute URL such as https://hub.example.com", raw)
	}
	switch u.Scheme {
	case "https", "wss":
		u.Scheme = "wss"
	case "http", "ws":
		if !allowInsecure {
			return "", fmt.Errorf("tunnel: %q must use https:// or wss:// (plain http is for tests only)", raw)
		}
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("tunnel: %q must use https:// or wss://", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("tunnel: %q must not have credentials, a query or a fragment", raw)
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = Path
	}
	return u.String(), nil
}

// run connects and serves until ctx is cancelled (spec 09 §9.1 steps 6-7).
func (d *dialer) run(ctx context.Context) {
	var backoff time.Duration
	for {
		start := time.Now()
		mux, err := d.connect(ctx)
		if err == nil {
			d.log.Info("tunnel connected", slog.String("url", d.url))
			d.onConnect()
			d.serve(ctx, mux)
			if ctx.Err() != nil {
				return
			}
			lived := time.Since(start)
			d.log.Warn("tunnel closed; reconnecting", slog.Duration("lived", lived.Round(time.Millisecond)))
			if lived > d.stableAfter {
				backoff = 0
			}
		}
		if ctx.Err() != nil {
			return
		}

		var wait time.Duration
		switch {
		case errors.Is(err, ErrTokenRejected):
			d.log.Error("tunnel: token rejected: re-install the agent from the portal",
				slog.Duration("retry_in", d.rejectedRetry))
			backoff, wait = 0, d.rejectedRetry
		default:
			backoff = nextBackoff(backoff, d.minBackoff, d.maxBackoff)
			wait = jitter(backoff)
			if err != nil {
				d.log.Warn("tunnel connect failed", slog.Any("error", err), slog.Duration("retry_in", wait))
			}
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// connect dials the WebSocket and starts the yamux server on it.
func (d *dialer) connect(ctx context.Context) (*yamux.Session, error) {
	hctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	c, resp, err := websocket.Dial(hctx, d.url, &websocket.DialOptions{HTTPClient: d.client, HTTPHeader: d.header})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, ErrTokenRejected
		}
		return nil, fmt.Errorf("tunnel: dial: %w", err)
	}
	// The connection outlives the handshake: it lives until ctx ends or
	// the session closes (spec 09 §14).
	nc := websocket.NetConn(ctx, c, websocket.MessageBinary)
	c.SetReadLimit(ReadLimit)
	mux, err := yamux.Server(nc, yamuxConfig(d.log))
	if err != nil {
		_ = nc.Close()
		return nil, fmt.Errorf("tunnel: yamux: %w", err)
	}
	return mux, nil
}

// serve answers the hub's streams with the handler until the session ends.
func (d *dialer) serve(ctx context.Context, mux *yamux.Session) {
	srv := &http.Server{
		Handler:           d.handler,
		ReadHeaderTimeout: readHeaderTimeout, // no WriteTimeout: it would cut streams (spec 09 §14)
		ErrorLog:          yamuxLogger(d.log),
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	stop := context.AfterFunc(ctx, func() { _ = mux.Close() })
	defer stop()
	_ = srv.Serve(mux) // returns once the session can't accept any more
	_ = mux.Close()
	_ = srv.Close()
}

// nextBackoff doubles the previous backoff within [lo, hi].
func nextBackoff(prev, lo, hi time.Duration) time.Duration {
	if prev < lo {
		return lo
	}
	return min(prev*2, hi)
}

// jitter spreads d by ±20 %, so agents restarted together don't retry in step.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64()))
}
