# Changelog

## Unreleased

## v0.18.0

- TOL-1: `ClusterPodSettings.Tolerations` (`[]PodToleration{Key, Operator, Value, Effect,
  TolerationSeconds}`), validated: at most `MaxPodTolerations` (16); key required and a label key;
  operator `Exists` or `Equal`; value only with `Equal` and a label value; effect `NoSchedule`,
  `PreferNoSchedule`, `NoExecute` or empty; `tolerationSeconds` only with `NoExecute`, 0 to 2^31.
  Constants `TolerationOpExists`, `TolerationOpEqual`, `TaintNoSchedule`, `TaintPreferNoSchedule`,
  `TaintNoExecute`.

## v0.17.0

- GPU models: the RTX 6000 family is offered: `RTXA6000` (NVIDIA-RTX-A6000), `RTX6000Ada`
  (NVIDIA-RTX-6000-Ada-Generation) and `RTXPRO6000` (NVIDIA-RTX-PRO-6000-Blackwell-*, min CUDA 12.8).

## v0.16.0

- CV-1, cluster view: `ClusterResources` (`NodeResources`, `ResourceTotals`: CPU, memory and GPU
  capacity, allocatable, requested and optional metrics usage), `ClusterPod`, `ClusterPodList`
  (namespaces, pods, `truncated`) and `MaxClusterPods` (2000), for
  `GET /api/v1/clusters/{id}/resources` and `/workloads`.

## v0.15.0

- P2-8, pod access (spec 13 §10.5): `SystemStatus.Pods` (`PodsStatus{LinksEnabled, LinksBaseURL,
  SSHEnabled}`), so clients can hide browser-link and SSH UI the hub does not offer.

## v0.14.0

- P2-3, SSH (spec 13 §10.4): `PodTemplate.User` (the SSH login name; "" = unknown) and
  `SSHPort` (2222). A pod may not declare port 2222 ("reserved for SSH").

## v0.13.0

- External endpoints (spec 12 §8): `ExternalEndpoint`, `ExternalEndpointSummary`,
  `CreateExternalEndpointRequest` with `Validate`, `ExternalHealth`, `CheckUpstreamURL` and
  `BlockedUpstreamIP` (SSRF guard), `MaxUpstreamURLLen`, `MaxAPIKeyLen`; ids `PrefixExternal`
  (`ext-`), `NewExternalEndpointID`, `IsExternalEndpointID`.

## v0.12.0

- P2-2, browser links (spec 13 §10.2): `PodPort.PathMode` (`strip`, the default, or `keep`;
  validated), `PathStrip` / `PathKeep`, `CreatePodLinkRequest{Port}` with `Validate`,
  `PodLink{URL, ExpiresAt}`, `PodLinkTicketTTL` (60 s) and `CodeLinksDisabled`
  (`links_disabled`).

## v0.11.0

- P2-1, billing v1: GPU and disk (spec 13 §10.1). No new dependencies.
  - `api/billing.go`: `PriceKind` (`gpu`, `disk`), `BillingPrice`, `SetPriceRequest` (+
    `Validate(now)`), `BillingPricesResponse` (`current`, `upcoming`, admin-only `history`),
    `BillingGroupBy` (day, month, user, model, cluster, pod), `BillingUsageQuery` with
    `ParseBillingUsageQuery(values, now, loc)` and `Values`, `BillingUsageRow`,
    `BillingUsageResponse`, `StatementLine`, `Statement`; constants `MicrosPerUnit`,
    `MicrosPerCent`, `DiskMonthHours` (730), `EventBillingPriceChanged`.
  - Money helpers: `ParseMoneyMicros` (exact decimal parse), `FormatMicros`, `FormatCents`,
    `RoundMicrosToCents` (half up); `ValidBillingCode` (≤ 64 printable ASCII).
  - `User.BillingCode` and `UpdateUserRequest.BillingCode` (validated). `GPUOffer.PricePerHourMicros`
    (nil: no price) and `Pod.CostMicros` (GPU + disk so far).

## v0.10.0

- P1-3/P1-4, the hub's GPU pod API. No new dependencies.
  - `Event.PodID` (`podId`, `omitempty`): the pod an event is about. Old clients ignore it.
  - `CodePodNotRunning` (`pod_not_running`): the 409 of exec, logs and port-forward on a pod
    that isn't running (logs also accept a failed pod). `CodeTooManySessions`
    (`too_many_sessions`): the 429 of the pod terminal at the hub's session limit, with Retry-After.
  - `PodEvent` and `PodEventList` (`items`, `kubernetesEvents`): the answer of
    `GET /api/v1/pods/{id}/events`, with `PodEventSource*` and `KubernetesEvents*` constants.

## v0.9.0

- P1-1, GPU pod types and validation (spec 13 §1.2, §3, §4, §5.1). No new dependencies.
  - `ids`: `PrefixPod` (`pod-`), `NewPodID`, `IsPodID`; `PodNamespace(userID)` (`hub-<userId>`,
    `""` for a non-user ID) and `IsPodNamespace` (`^hub-u-[a-z2-7]{10}$`).
  - Identity: `KubeGroupUsers` (`hub:users`), `PodIdentityGroup(role)` (the role's group, but
    `hub:users` for `user`; for pod logs, exec and port-forward), `AgentKubeGroups()` (the three
    kubectl groups plus `hub:users`). `KubeGroups()` and `KubeGroupForRole()` are unchanged.
  - GPU models: `GPUModel` (A40, H100, H200, B200), `OfferedGPUModels`, `GPUModel.Valid`,
    `ModelMinCUDA` (B200 12.8, others 12.4) and `ModelForProduct`, the first-token rule on the
    GFD product label (no substring match, no MIG, `-SHARED` stripped). `CUDAVersion` with
    `ParseCUDAVersion`, `String`, `IsZero` and integer `AtLeast` (12.10 ≥ 12.4).
  - Types (`api/pods.go`): `NodeInventory`, `StorageClassInfo`, `PodPhase` (+
    `ReportablePodPhase`), `PodStatus`, `ObjectRef`, `RestartRef`, `PodPort`, `PodTemplate`,
    `CreatePodRequest`, `PodDesired`, `Pod`, `GPUOffer`, `OfferQuery` (`ParseOfferQuery`,
    `Values`, `OfferSort*`) and `ClusterPodSettings`.
  - `AgentStatus` gains `podsSupported`, `nodes`, `storageClasses`, `pods`, `presentPodIds`
    and `presentNamespaces`; `DesiredState` gains `namespaces`, `deletePVCs`,
    `deleteNamespaces` and `restartPods`. All `omitempty`: old agents and hubs see the same JSON.
  - Validation: `CreatePodRequest.Validate(tpl, allowCustomImage)` (env names starting with
    `NVIDIA_` refused; `ValidImageRef`, a dependency-free subset of the distribution
    reference grammar; `ValidPortName`), `ClusterPodSettings.Validate`, and bounded checks of
    the new `AgentStatus` fields in `AgentStatus.Validate`.

## v0.8.0

- P1-0, the `user` role (doc 10 §2, spec 13 §1.1): the end user, who runs the platform's apps
  (GPU pod templates) and calls models but sees no infrastructure.
  - `RoleUser = "user"`, in `Roles` (now admin, operator, user, viewer: not a strict ladder, as
    a user sees less than a viewer) and `Role.Valid`, so create and update user accept it.
  - `KubeGroupForRole` returns `""` (no group) for `user`, and now also for unknown roles
    (before: viewers). The hub refuses `/k8s/*` without a group; the install manifest binds no
    group for users. `KubeGroups()` is unchanged.
  - `CodeNoKubeAccess` (`no_kube_access`): the 403 of `/k8s/*` for a role without kubectl.
  - `InferenceEndpointSummary` (`id`, `name`, `model`, `phase`, `url`) and
    `InferenceEndpoint.Summary()`: what `GET /api/v1/inference` and `/api/v1/inference/{id}`
    return to a user.

## v0.7.0

- Token metering through the LiteLLM add-on (spec 12 §4). New file `api/usage.go`:
  - `UsageCounters` (requests, errors, promptTokens, completionTokens, totalTokens),
    `UsageRow` (the group fields of the requested dimensions, plus the counters, flattened)
    and `UsageResponse` (`from`, `to`, `groupBy`, `rows`, `totals`), the body of
    `GET /api/v1/usage`. Usage is daily (UTC).
  - `UsageGroupBy` with `day`, `endpoint`, `model`, `user`, `token`, and `UsageGroupBys` (also
    the row sort order). A query groups by `day`, by one of the others, or by `day` and one of
    the others; default `day`. `UsageQuery.Dimension()` returns the one that isn't `day`.
  - `UsageQuery`, `ParseUsageQuery(url.Values, now)`, `UsageQuery.Normalize(now)` and
    `UsageQuery.Values()`. `from`/`to` are RFC 3339 times or dates (`2026-11-29`). `to`
    defaults to now and is rounded **up** to midnight UTC, so it is exclusive and today is
    included; `from` defaults to `to` minus 7 days and is rounded down. At most 400 days
    apart (`MaxUsageRange`). Unknown or repeated `groupBy` values, or two dimensions besides
    `day`, are refused. Filters `endpointId`, `userId` (IDs of their kind) and `model` (the
    served model name, model field limits). A parameter given twice is refused; unknown
    parameters are ignored.
  - `UsageDayFormat`: the layout of `UsageRow.day`.
  - Names in a row (`endpointName`, `clusterId`, `clusterName`, `username`, `tokenName`) are
    looked up by the hub and left out when the object no longer exists.
- `SystemStatus` (`GET /api/v1/system/status`) with `LiteLLMStatus` (`enabled`, `healthy`,
  `message`), so clients can show "Usage metering is not enabled".
- `CodeMeteringUnavailable` (`metering_unavailable`): the OpenAI-format 503 of a metered call
  while LiteLLM is down.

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
