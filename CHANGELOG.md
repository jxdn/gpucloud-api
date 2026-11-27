# Changelog

## Unreleased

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
