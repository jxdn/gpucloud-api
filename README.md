# gpucloud-api

[![ci](https://github.com/jxdn/gpucloud-api/actions/workflows/ci.yaml/badge.svg)](https://github.com/jxdn/gpucloud-api/actions/workflows/ci.yaml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

Shared contract for NUS-IT GPU Cloud: JSON API types, validation, IDs, version info, and the hub-agent tunnel library.

> **Status: pre-alpha.** Under construction, not for production use.

Part of **NUS-IT GPU Cloud**: a self-hosted control plane that connects Kubernetes clusters, deploys and exposes LLM inference endpoints (OpenAI-compatible), and gives you kubectl from a web portal or CLI.
Start at [gpucloud-platform](https://github.com/jxdn/gpucloud-platform): [quickstart](https://github.com/jxdn/gpucloud-platform#quickstart) (`make demo`), [connecting a cluster](https://github.com/jxdn/gpucloud-platform#connecting-a-real-cluster), [security notes](https://github.com/jxdn/gpucloud-platform#security-notes) and [troubleshooting](https://github.com/jxdn/gpucloud-platform#troubleshooting).

## Development

```bash
make lint    # golangci-lint
make test    # go test -race ./...
make build   # binaries into ./bin
```

For work across repos, clone [gpucloud-platform](https://github.com/jxdn/gpucloud-platform) and run
`make workspace`: it clones the sibling repos into one folder and writes a `go.work`.

## Packages

| Package | Purpose |
|---|---|
| `api` | JSON types shared by hub, agent, hubctl and portal, plus request validation (spec 09 §5) |
| `ids` | Cluster and endpoint IDs (`c-`/`ep-` + 10 base32 chars), secret tokens and their SHA-256 hashes |
| `version` | Build version and commit, set with `-ldflags`; `APIVersion` and `APIMinor` for the hub-agent version skew check (spec 11 §5) |
| `tunnel` | The hub-agent tunnel (spec 09 §9.1, spec 11 §2.1): WebSocket + yamux, with the hub as the yamux client |

### tunnel

The agent dials out; the hub then sends HTTP requests to the agent through the tunnel.

- **Hub:** after authenticating the agent, `tunnel.Serve(w, r, opts)` upgrades the request and
  returns a `*Session`. Keep the handler blocked on `<-sess.Done()`: the connection lives on the
  request's context. `sess.Transport()` is an `http.RoundTripper` to the agent (any URL host, e.g.
  `http://agent/healthz`); streaming and `101 Switching Protocols` upgrades work through it.
  `tunnel.Registry` keeps one session per cluster: `Put` closes a duplicate's older session,
  `Remove` ignores a session that was already replaced, and their callbacks run one at a time so
  status updates can't be reordered. Get the transport per request with `Registry.Transport`.
- **Agent:** `tunnel.Dial(ctx, hubURL, header, handler, opts)` connects to `wss://<host>/agent/v1/tunnel`,
  serves `handler` on every stream and reconnects until `ctx` ends: 1 s doubling to 30 s with
  ±20 % jitter, reset after a session that lived over 60 s; every 60 s after a `401`, logging
  `token rejected: re-install the agent from the portal`. `opts.RootCAs` adds the hub's CA (TLS 1.2+,
  always verified); `HTTPS_PROXY` is honoured; redirects are not followed.
- `http://` and `ws://` URLs are refused unless `DialOptions.AllowInsecure` is set, which only Go
  tests do.
- yamux keepalive every 15 s, write timeout 10 s; WebSocket messages up to 4 MiB (`ReadLimit`).


## License

Apache License 2.0. See [LICENSE](LICENSE).
