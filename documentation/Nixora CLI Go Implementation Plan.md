# Nixora CLI Go Implementation Plan

**Status:** Planning only  
**Scope:** Technical plan for a Go CLI client for the Nixora API Gateway. This document does not implement the CLI.

## 1. Goals and boundaries

Build a cross-platform `nixora` executable that lets developers authenticate, configure a workload, package and deploy a local project, follow operations, inspect logs and errors, and recover by rollback. The CLI is a client of the versioned gateway API. It must not access the gateway database, orchestrator, AWS resources, or provider credentials directly. It uses the same API contract and authorization model as the web client.

Priorities are safe source packaging, understandable terminal output, reliable recovery from interrupted network operations, secure credential storage, predictable scripting behavior, and useful context for human or AI-assisted diagnosis. Initial targets: Windows, macOS, and Linux, with amd64 and arm64 builds where dependencies permit.

## 2. Gateway contract and command inventory

The gateway implementation plan maps `login`, `deploy`, `status`, `logs`, and `rollback`. The current gateway code and route set provide a broader useful surface: auth/signup/refresh/device registration; workload resolve/list/get/patch/archive/delete; source bundle create/upload/complete/get; preflight create/get; deployments create/list/get/stream/logs/step output; approvals list/decide; and rollback create/get/stream. GitHub connection and source-reference flows are primarily web-console workflows and should not be presented as available CLI features until a supported CLI OAuth handoff is defined. Health endpoints are operational diagnostics rather than ordinary user commands.

### Proposed command tree

| Command | API / local behavior | Priority |
|---|---|---|
| `nixora login` | `POST /v1/auth/device/start`, then shared signup/login with `client_type=cli`; store session in OS credential store. Signup requires verification before login. | P0 |
| `nixora signup` | Explicit account creation command using `POST /v1/auth/signup` with `client_type=cli`. Prompt for the gateway-required user credentials and either new-organization details or an invitation token to join an existing organization. Do not log the user in unless the API explicitly returns a valid session and the account is verified; otherwise explain the email verification step and direct the user to `nixora login` after verification. | P0 |
| `nixora logout` | Revoke current session if supported by logout contract, then remove local credentials and active context. Handle server revocation failure while still clearing local session. | P0 |
| `nixora whoami` | `GET /v1/auth/me`, show identity and active organization, never token material. | P1 |
| `nixora org list` | Use the session-level organization list endpoint and show memberships. `org use` is deferred: the current gateway has no session organization-switch endpoint, and organization is pinned in the access token. | P1 |
| `nixora init` | Interactive project setup; detect root, collect workload name/type/environment/provider/runtime settings, resolve or create via `/v1/workloads/resolve`, and write a local `nixora.yaml` containing non-secret identifiers/settings. | P0 |
| `nixora workload list|show|configure|archive|delete` | Map to workload list/get/patch/archive/delete routes. Require confirmation for archive/delete; delete only when server allows it. Configuration changes use optimistic `expected_config_revision`. | P1 |
| `nixora deploy` | Resolve workload, create source bundle, upload, complete and poll verification, optionally run preflight, create deployment with idempotency key, then stream events until terminal state. | P0 |
| `nixora preflight` | Create/get preflight for active supported Cloudflare frontend workloads and selected immutable source; display ready/warnings/blocking and checks. `deploy` reuses a current report or asks to run one. | P1 |
| `nixora deployment list` | `GET /v1/deployments` with cursor and filters; `nixora deployment show <id>` uses deployment GET and presents immutable config/source snapshot and lifecycle. | P0 |
| `nixora status [deployment]` | Resolve an explicit ID or latest deployment for configured workload, fetch snapshot, optionally attach event stream. `--watch` reconnects with `Last-Event-ID`, deduplicates and refetches snapshot on expired cursor. | P0 |
| `nixora logs <deployment>` | Read logs endpoint; `--follow` uses log SSE and cursor replay; support step/level/time filters only when the API contract supports them. | P0 |
| `nixora deployment step <deployment> <step>` | Fetch current step output endpoint; render bounded safe output and trace ID. | P1 |
| `nixora explain <deployment>` | Combine deployment snapshot, failed step/error details, stable error code, and versioned `advice` (title, explanation, likely causes, fix steps, retry/support guidance). For `--for-ai`, emit a compact Markdown/plain-text incident context and copy it to clipboard when available; always also print it. | P1 |
| `nixora rollback <deployment>` | Create rollback with idempotency key, show selected target and immutable snapshot, stream rollback deployment/rollback resource until terminal. Provide `--target` only if gateway contract supports selecting one; otherwise source deployment determines target. | P0 |
| `nixora approval list <deployment>` / `nixora approval decide <deployment> --approve|--reject` | List and decide approvals. Display requester, deadline, binding/staleness and policy reason. Confirm decision interactively; `--yes` may be used in automation, but never bypass server authorization or separation-of-duties rules. | P2 |
| `nixora source status <bundle>` | Poll source bundle verification; useful for interrupted upload/deploy recovery. | P1 |
| `nixora doctor` | Local diagnostics: CLI version, config validity/permissions, credential-store availability, API reachability/readiness, auth validity, current organization, project root and packaging preview. Redact all secrets. | P1 |
| `nixora version` / `nixora completion <shell>` | Local version/build metadata and shell completions. | P1 |

`nixora explain` does not invent advice or diagnose by scraping raw logs. If the response has no structured advice, show stable error code, safe message, failed step, trace ID, deployment state and a link to available logs; label generic guidance as generic. Never send code, logs, deployment context, or credentials to an external AI service. The clipboard is an optional local convenience.

### Deferred pending API support

Do not ship `nixora plan`, `nixora cancel`, `nixora env`, `nixora secrets`, `nixora deploy --from-git`, or `nixora github connect` based on assumptions. Add them only after matching gateway routes and security semantics exist. No command may claim deployment cancellation, secret editing, or a client-side deployment plan when those are not backed by an API contract.

## 3. User experience contracts

Interactive use gets prompts and concise progress; non-interactive use must not prompt and must fail with actionable messages if required values are absent. `nixora signup` is independently invokable and must work in both interactive and automation modes: interactive prompts collect missing fields, while non-interactive mode requires the appropriate flags/environment inputs and never prompts for passwords. Read passwords from a secure prompt or stdin mechanism, not command-line flags where process listings may expose them. Signup success must clearly state whether verification is pending and what the user should do next. `nixora login` may offer signup as a shortcut but must refer to the same signup flow and must not duplicate account-creation logic. `--output table|json|yaml` applies to list/show commands; JSON/YAML go to stdout with no progress noise there. Human status/progress and diagnostics go to stderr when stdout is machine-readable. `--quiet` suppresses nonessential progress; `--verbose` adds request IDs and safe protocol detail. `--no-color` and `NO_COLOR` are honored. TTY detection governs spinners, prompts and color.

Use consistent command-level flags: `--api-url`, `--org`, `--project-root`, `--config`, `--output`, `--no-input`, `--verbose`, `--quiet`, and where meaningful `--timeout`. Avoid global flags with inconsistent meanings. Prefer explicit resource IDs in automation; infer latest deployment only when a workload context is unambiguous.

Errors should include a short action and, where present, the gateway trace ID. Render structured API errors by `code`, safe `message`, `details`, `retryable`, and `advice`; never print bearer tokens, device tokens, passwords, presigned upload URLs, raw environment values or secret-scanner matches. Keep stable exit codes: 0 success; 1 operational/API failure; 2 invalid command/input/config; 3 authentication/authorization; 4 project packaging/source validation; 5 operation failed or rejected; 6 interrupted/cancelled locally. Document exact mapping and avoid relying on text parsing in scripts.

## 4. Go architecture

Use a small dependency graph and explicit interfaces. Keep the CLI as a single Go module and build one binary. Proposed layout:

```text
nixora-cli/
  cmd/nixora/main.go
  internal/cli/                 # root and command registration, flags, prompts
  internal/config/              # config schema, precedence, validation
  internal/auth/                # login/signup/refresh/logout and credential store
  internal/api/                  # typed HTTP client, envelopes, errors, retry policy
  internal/events/              # SSE parsing, replay cursor, reconnect/dedupe
  internal/workload/            # workload operations and local binding
  internal/source/              # ignore evaluation, manifest, archive/checksum/upload
  internal/deploy/              # preflight, deploy, polling and rollback orchestration
  internal/explain/             # advice formatting and AI paste bundle
  internal/output/              # human/table/JSON/YAML rendering
  internal/clipboard/           # best-effort platform clipboard adapter
  internal/terminal/            # TTY, prompts, color and progress
  internal/telemetry/           # opt-in/safe CLI diagnostics only, if approved later
  documentation/
```

Use Cobra for command/flag ergonomics, Viper only if its implicit precedence remains explicit (a small typed config loader may be preferable), a standard YAML library for config and output, and `golang.org/x/crypto` only when required by token handling. Prefer Go standard library `net/http`, `encoding/json`, `context`, `crypto/sha256`, `archive/zip` or a documented deterministic archive format. Select dependencies during implementation after checking maintenance, license, platform support, and gateway compatibility. Pin versions in `go.mod`/`go.sum`; do not embed a client secret.

The API package owns base URL normalization, bearer auth injection, organization context, request IDs, JSON envelopes, typed errors, pagination, retry classification and redaction. It must support context cancellation and bounded request/response sizes. Never automatically retry non-idempotent writes unless the same idempotency key is preserved. Retry transient reads and stream reconnects with exponential backoff and jitter, honoring `Retry-After`; cap attempts/duration and stop on context cancellation. A repeated idempotency key with a different payload is a hard conflict surfaced to the user.

## 5. Configuration and credentials

Precedence: explicit flags, environment variables (`NIXORA_*`), project `nixora.yaml`, user config, defaults. Project config contains only non-secret values: API base URL, workload ID/name, default environment/provider/runtime, organization ID, and packaging settings. Validate schema version and reject unknown critical fields; preserve comments where feasible. Support a user config under the platform config directory with restrictive permissions.

Access tokens and refresh tokens belong in the OS credential manager (Windows Credential Manager, macOS Keychain, Linux Secret Service/libsecret). If secure storage is unavailable, fail login with clear guidance and never silently write plaintext tokens. A session-only mode may be added only when it can securely pass the authenticated session to the next operation; a standalone `login --session-only` that exits without persisting credentials is misleading and should not be offered. Refresh under a single-process lock, rotate atomically, handle revoked/reused refresh families by clearing local credentials, and never log token values. Device registration metadata is not a login credential; store only what the current auth flow needs, with device token protected as a secret.

## 6. Deploy and source package workflow

1. Resolve the project root in order: `--project-root`, nearest `nixora.yaml`/`nixora.json`, Git root, known runtime files, current directory. Confirm the detected path in interactive mode when ambiguous.
2. Resolve/create workload. Require explicit workload type and target settings if missing; write local binding only after successful server response.
3. Build a file manifest using gateway-plan ordering: Nixora defaults, `.gitignore`, `.dockerignore`, `.nixoraignore`, command `--exclude` flags. Keep useful ignore metadata where safe. Exclude VCS, dependencies, caches, build output, local editor state, temp/log files and `.env`/`.env.*` by default. Never follow symlinks outside project root; avoid path traversal and special files.
4. Show file count, excluded count, compressed size estimate, checksum, and ignore sources. Warn/fail for env files, dependency folders, size/count limits and large binaries. Provide `nixora deploy --dry-run` as a local package preview only; explain that this is not a gateway/provider plan.
5. Produce deterministic archive bytes or a documented content digest; compute SHA-256 and size before upload. Ensure manifest and archive cannot change between checksum and upload (stage immutable temp file, restrictive permissions, cleanup on exit).
6. Create source bundle, upload through the presigned form or gateway upload route returned by API, complete verification, and poll source-bundle state with bounded backoff. Do not expose presigned URL in logs. Resume only when server semantics permit; otherwise report safe recovery steps.
7. For supported workloads, create or reuse a preflight bound to exact source fingerprint/config revision/options/ruleset. Display findings and block on server-reported blocking checks. Do not treat local checks as replacing server gate.
8. Create deployment with one generated idempotency key per logical attempt and the verified source reference/preflight ID. Persist enough non-secret operation metadata to resume after interruption.
9. Stream events with durable cursor and deduplication. On expired cursor, fetch current deployment and reconnect from a fresh cursor. On terminal state, fetch final snapshot, print URL and trace ID, and return success only for succeeded state.

## 7. `explain` output contract

Default human output sections: deployment identity/workload/environment/status/time; failed step and error code/message; explanation; likely causes; ordered fix steps; retry guidance; support guidance; trace ID; logs/status follow-up commands. Clearly indicate absent fields. Preserve advice catalog/schema versions for support diagnostics.

`--for-ai` creates deterministic plain text or Markdown with labeled sections: “Nixora deployment context”, CLI/gateway version if known, deployment ID, workload/environment/provider/runtime, deployment/config revision, source fingerprint (never source contents), state and timestamps, failed step, stable error code, sanitized safe message, structured advice, relevant bounded log excerpts only when explicitly requested, and trace ID. Add a note that credentials and source files are intentionally omitted. Copy best-effort; if clipboard access fails, print the complete text and say it was not copied. Offer `--format text|json` and `--copy` as explicit variants if desired. Redact secret-like values and cap output size.

## 8. Authentication and API contract handling

Follow the actual gateway auth flow: register CLI installation metadata with `/v1/auth/device/start`; then use the shared signup/login endpoints with `client_type=cli`. The dedicated `nixora signup` command submits the exact signup schema, including required user fields and exactly the supported organization-creation or invitation-joining fields. Validate mutually exclusive organization-vs-invitation inputs client-side for clear feedback, while treating the gateway as authoritative. Signup is not a login: show a privacy-safe confirmation and verification instructions without storing tokens unless the API has returned valid credentials and its contract allows this verified account to authenticate. Do not assume the CLI can verify email locally; use the documented verification link/web flow and, if the user supplies a verification token, call the gateway's verification endpoint only if that endpoint's schema supports it. `nixora login` must reject unverified accounts with a clear “verify email, then retry” message. Login includes registered device credentials as required by current schema. Device registration itself must never be treated as authorization. Use refresh endpoint on expiry and clear credentials safely on refresh-family failure. Support separate CLI and web sessions for the same user. Organization-scoped APIs always use selected organization context and enforce endpoint permissions server-side.

Generate OpenAPI-derived client types or maintain hand-written typed request/response structures checked against gateway OpenAPI in CI; do not fork business semantics. Normalize gateway envelopes and preserve unknown response fields where forward compatibility matters. Treat error `advice` as structured, versioned data, not as an untrusted instruction. API version compatibility must be explicit and errors for unsupported versions actionable.

## 9. Security and privacy

- Upload only manifest-approved files; never include credentials, `.env` values, git credentials, cloud credentials, private keys, local token/config directories, or parent-directory files.
- Apply archive path validation; prevent symlink escape, zip slip, case-folding collisions on Windows, and inconsistent Unicode paths.
- Redact auth headers, cookies, passwords, refresh/device tokens, presigned query strings, and secret-scanner findings from logs/errors/telemetry.
- Bind HTTPS verification on by default. Permit custom CA/proxy configuration through documented transport settings; no insecure TLS switch in normal production command paths.
- Validate API URL scheme and avoid forwarding credentials across redirects to another origin.
- Use short-lived buffers where practical and never persist API bodies that contain sensitive fields.
- `--for-ai` is local formatting/copy only; no AI provider/network call.
- Make any telemetry opt-in, minimal, documented, and disabled until a privacy review establishes payloads and retention.

## 10. Testing and quality plan

Implementation acceptance should include unit tests for config precedence, path/root resolution, ignore precedence, archive safety, redaction, errors/exit codes, formatting, advice rendering and cursor dedupe; API contract tests using gateway OpenAPI and sanitized fixtures; HTTP integration tests for refresh, idempotent writes, upload/verification, preflight binding, deployment and rollback; fake SSE server tests for replay, duplicate delivery, heartbeat, disconnect, terminal close and expired cursors; OS credential-store tests via adapters/mocks; packaging tests across Windows/macOS/Linux including symlinks and case collisions; and end-to-end staging smoke tests.

Release checks: `gofmt`, `go vet`, static analysis, dependency/license review, unit/contract tests, race tests on supported runners, reproducible cross-platform builds, checksums/signatures and an upgrade/uninstall story. Test policy is for the future implementation phase; this planning task has not run tests or changed code.

## 11. Delivery phases

1. **Foundation:** module, root command, config, typed API client, error model, output modes, secure credential-store abstraction, release pipeline.
2. **Account and workload:** explicit signup and login flows, verification guidance, refresh/logout/whoami, organization selection, init and workload CRUD.
3. **Safe source pipeline:** root detection, ignore engine, package preview, deterministic bundle, upload/verification recovery.
4. **Deployment core:** optional supported preflight, create deployment, SSE status, list/show/status and JSON output.
5. **Operations:** logs/follow, step output, rollback and rollback stream, source status.
6. **Diagnosis and governance:** explain/AI paste format, approvals, doctor, completions and polish.
7. **Hardening:** security/platform matrix, staging acceptance, signed releases and documentation.

Each phase is gated on confirmed gateway schemas and acceptance examples. `nixora.yaml` schema, command names, output contract and error codes should be published before broad adoption.

## 12. Decisions to confirm during implementation

- API base URL and environment-selection policy.
- Exact workload route prefixes and auth schemas from OpenAPI.
- Whether device credential is required on login and how device registration renewal works.
- Clipboard dependency and per-OS behavior.
- Archive format and deterministic metadata requirements.
- Project config name/schema and whether multiple workload profiles are supported.
- Which approval roles and CLI OAuth paths are available.
- Whether deployment events include enough advice/context or require deployment GET plus step GET.

## 13. Gateway contract gaps found during CLI implementation

- The current login API does not accept an organization choice; it selects an active membership server-side and embeds it in the access token. `nixora org list` is available, but `nixora org use` must remain unavailable until the gateway adds a supported session or token organization-switch flow. The CLI validates `--org` against the active token claim instead of pretending a local config change changes authorization.
- The current source-bundle upload API supports an authorized gateway multipart upload, so the first CLI implementation uses that route and does not expose presigned upload credentials. The gateway currently enforces a 100 MiB bundle limit.
- Secure keyring storage is provided by the host OS credential service. The `--session-only` fallback cannot be supported as a separate one-command login flow because each CLI command is a separate process; do not report a successful login if no credential is available to subsequent invocations. Use the external secret-manager token environment option or install/configure an OS credential service.
- Preflight and source verification are asynchronous. The CLI must preserve their IDs in recovery guidance and bind the preflight ID to the exact verified source fingerprint and workload revision on the subsequent deployment request.

