# gpucloud-api

[![ci](https://github.com/jxdn/gpucloud-api/actions/workflows/ci.yaml/badge.svg)](https://github.com/jxdn/gpucloud-api/actions/workflows/ci.yaml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

Shared contract for NUS-IT GPU Cloud: JSON API types, validation, IDs, version info, and the hub-agent tunnel library.

> **Status: pre-alpha.** Under construction, not for production use.

Part of **NUS-IT GPU Cloud**: a self-hosted control plane that connects Kubernetes clusters, deploys and exposes LLM inference endpoints (OpenAI-compatible), and gives you kubectl from a web portal or CLI.
Start at [gpucloud-platform](https://github.com/jxdn/gpucloud-platform).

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
| `version` | Build version and commit, set with `-ldflags` |

The `tunnel` package arrives in task T07.


## License

Apache License 2.0. See [LICENSE](LICENSE).
