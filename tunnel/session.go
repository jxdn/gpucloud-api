// Package tunnel is the hub-agent tunnel (spec 09 §9.1, spec 11 §2.1).
//
// The agent dials the hub over a WebSocket (wss://) and multiplexes HTTP
// streams over it with yamux. The roles are reversed above the WebSocket:
// the hub is the yamux client and opens streams, the agent is the yamux
// server and answers each stream with its http.Handler. So the hub can call
// the agent's HTTP API (/healthz, /k8s/, /svc/) without the agent ever
// listening on a port.
//
//   - Hub: Serve accepts the WebSocket in an HTTP handler and returns a
//     Session; Session.Transport sends requests to the agent. Registry keeps
//     one Session per cluster.
//   - Agent: Dial connects, serves its handler on the session and reconnects
//     with backoff until its context ends.
package tunnel

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/hashicorp/yamux"
)

// Protocol constants (spec 09 §7.1, §9.1).
const (
	Path               = "/agent/v1/tunnel" // the hub's tunnel route
	HeaderClusterID    = "X-Hub-Cluster-ID"
	HeaderAgentVersion = "X-Hub-Agent-Version"
	// HeaderAPIVersion carries the gpucloud-api module version the agent was
	// built with (version.APIVersion), so the hub can warn when the minor
	// versions differ (spec 11 §5). Agents omit it when the version is unknown.
	HeaderAPIVersion = "X-Hub-API-Version"
)

// ReadLimit bounds one WebSocket message. yamux frames are at most its
// stream window (256 KiB) plus a 12-byte header, far above the WebSocket
// library's 32 KiB default (spec 09 §14) and far below this.
const ReadLimit = 4 << 20

// yamux settings (spec 09 §9.1 step 4).
const (
	keepAliveInterval      = 15 * time.Second
	connectionWriteTimeout = 10 * time.Second
)

// Hub-side transport settings (spec 09 §9.1, hub step 4).
const (
	maxIdleConnsPerHost = 16
	idleConnTimeout     = 90 * time.Second
)

func yamuxConfig(log *slog.Logger) *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = keepAliveInterval
	cfg.ConnectionWriteTimeout = connectionWriteTimeout
	cfg.LogOutput = nil
	cfg.Logger = yamuxLogger(log)
	return cfg
}

// yamuxLogger routes yamux's log lines ("[ERR] yamux: keepalive failed", ...)
// to slog at warn level.
func yamuxLogger(l *slog.Logger) *log.Logger {
	return slog.NewLogLogger(l.Handler(), slog.LevelWarn)
}

func orDiscard(l *slog.Logger) *slog.Logger {
	if l == nil {
		return slog.New(slog.DiscardHandler)
	}
	return l
}

// Session is one open tunnel, seen from the hub.
type Session struct {
	mux       *yamux.Session
	transport *http.Transport
	closeOnce sync.Once
	closeErr  error
}

// ServeOptions configure Serve.
type ServeOptions struct {
	Logger *slog.Logger // nil = discard
}

// Serve upgrades an agent's request to the tunnel and returns the session.
// Authenticate the agent before calling it. On error the response has
// already been written.
//
// The connection lives as long as r's context, so the handler must not
// return until the session is done: block on <-Session.Done() (spec 09 §14).
func Serve(w http.ResponseWriter, r *http.Request, opts ServeOptions) (*Session, error) {
	// Default options: no compression, and a browser Origin must match the
	// Host (agents send no Origin).
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil, fmt.Errorf("tunnel: accept: %w", err)
	}
	nc := websocket.NetConn(r.Context(), c, websocket.MessageBinary)
	c.SetReadLimit(ReadLimit) // after NetConn, which lifts the limit entirely
	mux, err := yamux.Client(nc, yamuxConfig(orDiscard(opts.Logger)))
	if err != nil {
		_ = nc.Close()
		return nil, fmt.Errorf("tunnel: yamux: %w", err)
	}
	return newSession(mux), nil
}

func newSession(mux *yamux.Session) *Session {
	s := &Session{mux: mux}
	s.transport = &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return mux.Open()
		},
		MaxIdleConnsPerHost: maxIdleConnsPerHost,
		IdleConnTimeout:     idleConnTimeout,
		ForceAttemptHTTP2:   false,
	}
	go func() {
		<-mux.CloseChan()
		s.transport.CloseIdleConnections()
	}()
	return s
}

// Transport returns the http.RoundTripper that sends requests to the agent
// through this session. The URL's host is ignored; use http://agent/....
// It is cached for the session's lifetime: get it from the current session
// for each request, never keep it after the session is done (spec 09 §14).
func (s *Session) Transport() http.RoundTripper { return s.transport }

// Done is closed when the session ends, from either side.
func (s *Session) Done() <-chan struct{} { return s.mux.CloseChan() }

// Close ends the session and every stream in it.
func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.mux.Close()
		s.transport.CloseIdleConnections()
	})
	return s.closeErr
}

// Closed reports whether the session has ended.
func (s *Session) Closed() bool { return s.mux.IsClosed() }

var _ io.Closer = (*Session)(nil)
