# Changelog

## Unreleased

## v0.6.0

- Version skew detection (spec 11 §5): hub and agent must use the same gpucloud-api minor
  version. New `tunnel.HeaderAPIVersion` (`X-Hub-API-Version`): the agent sends the
  gpucloud-api version it was built with on the tunnel, status and desired-state requests,
  and omits it when the version is unknown.
- `version.APIVersion()`: the gpucloud-api module version of the running binary, read from
  `runtime/debug.ReadBuildInfo` (follows a `replace` to a tagged module). Returns `""` for
  workspace and directory-replace builds (`(devel)`), so those never warn.
- `version.APIMinor(v)`: `"vMAJOR.MINOR"` of a version or pseudo-version, `""` when the
  version is empty or malformed (treat as unknown). `version.ModulePath`.
- No breaking changes: agents built against v0.5.0 don't send the header, and the hub treats
  them as unknown.

## v0.5.0

- T15: `AgentStatus.Validate` now checks the endpoint statuses (spec 09 §9.3, §9.6): at most
  `MaxStatusEndpoints` (1000) entries; each `id` an endpoint ID (`ids.IsEndpointID`) and not
  repeated; `phase` one of `Deploying`, `Ready`, `Failed`; `replicas` and `readyReplicas`
  0..1,000,000; `message` valid UTF-8 and at most `MaxEndpointMessageLen` (2048) bytes. It
  also checks `presentEndpointIds`: at most 1000 entries, each an endpoint ID, no duplicates.
  Reports that were valid before stay valid unless they carry such bad entries.
- `ReportablePhase(EndpointPhase)`: the phases an agent may report. `Pending` and `Deleting`
  belong to the hub.

## v0.4.0

- `CreateInferenceRequest.Validate`: `model` must not start with `-`. vLLM takes the model as
  its first positional argument (spec 09 §8.1), so it would be read as an option. Applies to
  every runtime. Requests that were valid before stay valid unless their model starts with `-`.
- Kube proxy identity constants shared by hub and agent (doc 10 §9): `HeaderIdentityPrefix`,
  `HeaderIdentityUser` (`X-Hub-Identity-User`), `HeaderIdentityGroup` (`X-Hub-Identity-Group`),
  `KubeGroupAdmins` (`hub:admins`), `KubeGroupOperators` (`hub:operators`), `KubeGroupViewers`
  (`hub:viewers`), plus `KubeGroups()` and `KubeGroupForRole(Role)` (unknown roles map to viewers).
- `CodeEndpointNotReady` (`endpoint_not_ready`), the 503 code of the inference proxy (spec 09 §7.4).
- `CreateTokenWithPasswordRequest`: the embedded `LoginRequest` is tagged `tstype:",extends"`
  so tygo emits `extends LoginRequest` instead of a nested field. The JSON is unchanged (flat).

## v0.3.0

- T07: `tunnel` package, the hub-agent tunnel (spec 09 §9.1, spec 11 §2.1). Hub side:
  `Serve` (WebSocket accept → `yamux.Client`), `Session` (`Transport`, `Done`, `Close`, `Closed`)
  and `Registry` (`NewRegistry`, `Put`, `Remove`, `Get`, `Transport`, `Close`, `CloseAll`, `Len`).
  Agent side: `Dial` (WebSocket dial → `yamux.Server`, serves an `http.Handler`, reconnects with
  backoff; `DialOptions` with `RootCAs`, `Proxy`, `AllowInsecure`, `Logger`, `OnConnect`) and
  `ErrTokenRejected`. Constants `Path`, `HeaderClusterID`, `HeaderAgentVersion`, `ReadLimit`.
  New dependencies `github.com/coder/websocket` v1.8.15 and `github.com/hashicorp/yamux` v0.1.2.
- `AgentStatus.Validate`: versions at most 128 characters, `nodeCount` and `gpuAllocatable`
  0..1,000,000, `appliedRevision` not negative (`MaxAgentVersionLen`, `MaxReportedCount`). Moved
  from the hub; the hub still cuts an over-long `applyError` instead of refusing it.

## v0.2.0

- AUTH-01: auth types from doc 10 §11: `Role` (`RoleAdmin`, `RoleOperator`,
  `RoleViewer`, `Roles`, `Role.Valid`), `ProviderLocal`, `User`, `ProviderInfo`,
  `LoginRequest`, `LoginResponse`, `CreateTokenWithPasswordRequest`
  (`DefaultPasswordTokenExpiresIn`), `ChangePasswordRequest`, `APIToken`,
  `CreateTokenRequest`, `CreateTokenResponse`, `CreateUserRequest`,
  `CreateUserResponse`, `UpdateUserRequest`, `ResetPasswordResponse`.
- Validation: `ValidUsername`, `NormalizeUsername`, and `Validate` on
  `CreateUserRequest`, `UpdateUserRequest`, `CreateTokenRequest` and
  `CreateTokenWithPasswordRequest`. The password policy stays in the hub.
- Token `expiresIn`: a Go duration up to 8760h (`MaxTokenExpiresIn`); `"0"` asks for no
  expiry, which the hub accepts only when `HUB_TOKEN_ALLOW_NO_EXPIRY=true`.
- Auth error codes: `CodeUnauthenticated`, `CodeInvalidCredentials`,
  `CodeForbidden` (moved from the hub), `CodeNoAccess`, `CodeAccountDisabled`,
  `CodePasswordChangeRequired`, `CodeCSRF`, `CodeLastAdmin`, `CodeRateLimited`,
  `CodeProviderUnavailable`.
- `Event` gains `actor` and `ip` (doc 10 §14), both omitted when empty.
- `SystemCA` (`{pem, sha256}`, GET /api/v1/system/ca, doc 11 §2.5), moved from the hub.
- `ids`: `NewUserID`/`IsUserID` (`u-`) and `NewAPITokenID`/`IsAPITokenID` (`t-`).

## v0.1.0

- T02: shared API types (`api`), request validation, IDs and tokens (`ids`).

## v0.0.2

- T01: repo bootstrap.
