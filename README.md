# Nixora CLI

The Nixora CLI is a Go client for account, workload, source upload, deployment, and troubleshooting workflows exposed by the Nixora API Gateway.

## Download and install

Download the latest published release from [GitHub Releases](https://github.com/nixora-hq/nixora-cli/releases). Choose the archive for your operating system and processor:

- **Windows:** ZIP archive; choose `x86_64`/`amd64` for most PCs or `arm64` for Windows on ARM.
- **macOS:** TAR.GZ archive; choose `x86_64` for Intel Macs or `arm64` for Apple silicon.
- **Linux:** TAR.GZ archive; choose the architecture matching your machine, usually `x86_64` or `arm64`.

Extract the archive and put the `nixora` executable (`nixora.exe` on Windows) in a directory on your `PATH`. The archive includes the CLI and project license/readme. For each release, download `checksums.txt` from the same release and compare the archive's SHA-256 checksum before installing it.

### Windows PowerShell

After downloading the Windows ZIP and `checksums.txt` to your Downloads folder, calculate the archive hash:

```powershell
$installDir = Join-Path $HOME "bin\nixora"
New-Item -ItemType Directory -Force -Path $installDir | Out-Null
$archive = Get-ChildItem (Join-Path $HOME "Downloads\nixora_*_Windows_*.zip") |
  Sort-Object LastWriteTime -Descending |
  Select-Object -First 1
Get-FileHash -Algorithm SHA256 $archive.FullName
```

Compare that hash with the matching archive entry in the release's `checksums.txt`. If it matches, extract and run the CLI:

```powershell
Expand-Archive -LiteralPath $archive.FullName -DestinationPath $installDir -Force
& (Join-Path $installDir "nixora.exe") version
```

Add that install directory to your user `PATH` in Windows Environment Variables, then open a new terminal and run `nixora version`.

### macOS or Linux

After downloading the matching TAR.GZ archive to Downloads, run the commands for your platform in a terminal:

```sh
# Linux
archive=$(ls -t "$HOME"/Downloads/nixora_*_Linux_*.tar.gz | head -n 1)

# macOS: use this instead of the Linux archive assignment above.
# archive=$(ls -t "$HOME"/Downloads/nixora_*_Darwin_*.tar.gz | head -n 1)

# Calculate the archive hash before extracting, then compare it with the
# matching filename entry in the release's checksums.txt.
case "$(uname -s)" in
  Darwin*) shasum -a 256 "$archive" ;;
  *)       sha256sum "$archive" ;;
esac

mkdir -p "$HOME/.local/bin"
tar -xzf "$archive" -C "$HOME/.local/bin" nixora
chmod 0755 "$HOME/.local/bin/nixora"
"$HOME/.local/bin/nixora" version
```

Ensure `$HOME/.local/bin` is on your `PATH` (add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile if needed), then open a new terminal and run `nixora version`.

> If the Releases page has no published release yet, install from source using the development instructions below.

## Update

```sh
nixora update          # download, verify and install the latest release
nixora update --check  # only report whether a newer release is available
```

`nixora update` verifies the download against the release's `checksums.txt` and replaces the executable you ran. Login and project settings are kept. Versions 0.1.2 and earlier don't have this command; install the latest release once using the steps above.

## Build from source

Install Go 1.23 or later, then run from the project directory:

```sh
go mod download
go build -o nixora .
```

Development builds default to `http://localhost:8000`. Set `NIXORA_API_URL` or pass `--api-url` to use another gateway. Public release binaries use the `NIXORA_API_URL` Actions variable configured in the repository when the release workflow builds them; set that variable before publishing a release. The CLI stores session and device credentials through the operating system credential manager; if that is unavailable, login fails without writing plaintext credentials.

## Quick start

```sh
nixora signup
nixora verify-email  # paste the token at the masked prompt, or use NIXORA_VERIFICATION_TOKEN
nixora login
nixora init --name my-service --type backend_api --environment dev --provider aws --runtime-target ecs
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
  - `init` accepts only these environments: `preview`, `dev`, `staging`, `qa`, `prod`, `uat`.
  - `workload archive`, `workload unarchive` and `workload delete` act only on the workload you name: `nixora workload archive --workload-id <id> --confirm [--reason text]`, `nixora workload unarchive --workload-id <id> [--reason text]`. They never fall back to the workload in `nixora.yaml`.
- Deployments: `deploy`, `preflight`, `deployment list|show|step`, `status`, `logs [--step builder] [--follow]`, `explain`, `rollback`, `approval list|decide`, `source status`
- Utilities: `doctor`, `version`, `update [--check]`, `completion`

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
