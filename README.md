# Nixora CLI

The Nixora CLI is a Go client for account, workload, source upload, deployment, and troubleshooting workflows exposed by the Nixora API Gateway.

## Build

Install Go 1.23 or later, then run:

```sh
go mod download
go build -o nixora .
```

The initial API URL defaults to `http://localhost:8000`. Set `NIXORA_API_URL` or pass `--api-url` to target another gateway. The CLI stores session and device credentials through the operating system credential manager; if that is unavailable, login fails without writing plaintext credentials.

## Quick start

```sh
nixora signup
nixora verify-email  # paste the token at the masked prompt, or use NIXORA_VERIFICATION_TOKEN
nixora login
nixora init --name my-service --type backend_api --environment development --provider aws --runtime-target ecs
nixora deploy --dry-run
nixora deploy
nixora deployment list
nixora status <deployment-id> --watch
nixora logs <deployment-id> --follow
nixora explain <deployment-id> --for-ai
```

For a Cloudflare frontend workload, deploy reports the verified source bundle ID when preflight is required. Run `nixora preflight <source-bundle-id>`, then retry with the returned preflight ID using `nixora deploy --preflight-id <id>`.

## Commands

- Account: `signup`, `verify-email`, `resend-verification`, `login`, `logout`, `whoami`, `org list`
- Workloads: `init`, `workload list|show|configure|archive|unarchive|delete`
  - `workload archive`, `workload unarchive` and `workload delete` act only on the workload you name: `nixora workload archive --workload-id <id> --confirm [--reason text]`, `nixora workload unarchive --workload-id <id> [--reason text]`. They never fall back to the workload in `nixora.yaml`.
- Deployments: `deploy`, `preflight`, `deployment list|show|step`, `status`, `logs [--step builder] [--follow]`, `explain`, `rollback`, `approval list|decide`, `source status`
- Utilities: `doctor`, `version`, `completion`

`nixora logs <deployment>` prints the deployment log followed by the builder step's output, read from `details.build_logs` of `GET /v1/deployments/{id}/steps/builder`. `nixora logs <deployment> --step builder` prints only the build logs. With `--output json|yaml` they appear under `build_logs`.

Global flags may appear before the command: `--api-url`, `--org`, `--config`, `--output table|json|yaml`, `--no-input`, and `--no-color`. Human output uses terminal-aware colors and progress indicators; `--no-color` or the `NO_COLOR` environment variable disables color. JSON/YAML output stays plain for scripts. `--org` must match the organization embedded in the login session; the current gateway does not expose organization switching for an existing session. Invitation and verification tokens are entered at masked prompts or provided through `NIXORA_INVITATION_TOKEN` / `NIXORA_VERIFICATION_TOKEN`; avoid passing tokens on command lines.

## Configuration

Project configuration is stored in `nixora.yaml` and contains non-secret workload identifiers/settings only. User configuration is stored under the platform's standard user config directory. `NIXORA_API_URL`, `NIXORA_ORG`, `NIXORA_ACCESS_TOKEN`, and `NIXORA_REFRESH_TOKEN` can be supplied by an external secret manager or deployment environment.

Use `nixora --help` for command names and `documentation/Nixora CLI Go Implementation Plan.md` for architecture, gateway contracts, source-packaging rules, and the remaining implementation decisions.

## Terminal output

Human output follows the *Nixora CLI — Terminal UX* Figma design: status glyphs
(`✓ ✗ ! ● ○ ◐ ⊘`) always paired with a word, a dark/light colour palette, spinners
and an upload progress bar on interactive terminals. `--output json|yaml` stays
plain and parseable.

| Variable | Effect |
| --- | --- |
| `NO_COLOR` / `--no-color` | Disable colour |
| `FORCE_COLOR=1` or `CLICOLOR_FORCE=1` | Colour even when output is piped (e.g. CI logs) |
| `NIXORA_THEME=light\|dark` | Pick the palette (default: dark, or from `COLORFGBG`) |
| `NIXORA_ASCII=1` | ASCII glyphs (`[ok] [x] [!]`) instead of Unicode |

Non-TTY output (pipes, CI) automatically uses ASCII glyphs and no spinners.
Build metadata for `nixora version` can be set with
`-ldflags "-X github.com/nixora-hq/nixora-cli/internal/cli.Commit=<sha> -X github.com/nixora-hq/nixora-cli/internal/cli.BuildDate=<date>"`.
