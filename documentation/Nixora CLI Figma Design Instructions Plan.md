# Nixora CLI Figma Design Instructions Plan

**Purpose:** Instructions for a Figma agent to create a design system and terminal UX specifications for the planned Nixora Go CLI. This is a design brief, not an implementation request. The deliverable is terminal interface design: command syntax, interactive prompts, progress states, tables and message layouts. Do not design a separate web dashboard.

## 1. Source of truth

Use `documentation/Nixora CLI Go Implementation Plan.md` as the product and command source of truth. Design only commands and states described there. Mark deferred capabilities such as deploy cancellation, secrets management, client-side plans and CLI GitHub OAuth as out of scope. Treat all terminal screens as text-first layouts that work in 80-column terminals and degrade cleanly at narrow widths. Do not rely on color alone.

## 2. Figma file and pages

Create a Figma file named **Nixora CLI — Terminal UX** with these pages:

1. **Read Me** — audience, principles, scope, assumptions, terminal frame sizes, accessibility and status legend.
2. **Tokens & Components** — typography, spacing, semantic colors, icons/glyphs, borders, tables, prompts, alerts, progress indicators, code blocks and command snippets.
3. **Command Reference** — command tree, common flags, output modes, sample help screens and completion behavior.
4. **First Run & Account** — welcome/help, dedicated signup flow, login flow, email verification notice, organization selection, secure-store fallback and logout.
5. **Project Setup & Packaging** — root detection, `init`, workload setup, ignore preview, source manifest, unsafe-file warning and bundle limit failure.
6. **Deploy & Preflight** — preflight findings, upload/verification progress, deployment event stream, reconnect state, success and failure.
7. **Operations & Recovery** — deployment list/show, status watch, logs/follow, step output, rollback target/context and rollback completion/failure.
8. **Explain & Approvals** — advice card translated into terminal sections, `--for-ai` output/copy success/failure, approval list/decision and stale approval handling.
9. **Automation & Errors** — JSON output, stderr/stdout separation examples, non-TTY behavior, exit code reference and representative API errors.

Use reusable components and variants instead of duplicating layouts. Include annotated interactions and keyboard navigation for every interactive flow.

## 3. Visual direction

Design a calm, precise developer tool. Use a dark terminal canvas as the primary presentation and a light variant to show that meaning survives theme changes. Keep the Nixora identity restrained: one accent color for primary actions/highlights, neutral surfaces for routine information, green for success, amber for caution, red for failure, and blue/cyan for informational links or active progress. Pair each status color with an icon/label. Use a highly legible monospace face for commands, IDs, logs, and structured data; use a clear sans-serif only for Figma annotations. Avoid decorative panels, gradients, large logos, excessive ASCII art, and emoji-dependent status meaning.

Set frames at 80 columns by 24 rows (baseline), 120 by 36 (wide), and a narrow 60-column case. Show wrapping, truncation, horizontal scrolling decisions and pager behavior. Keep core action and error visible without scrolling; longer logs/advice may scroll or page. Provide non-color distinctions and focus/selected states.

## 4. Shared components

Create components with states for:

- Command prompt and shell command block (copy affordance in the Figma spec only; actual CLI is terminal text).
- Single/multi-select prompt, text input, masked password, confirmation, validation error and no-input failure.
- Status badge with icon and text; deployment lifecycle states: queued, awaiting approval, analyzing, building, deploying, succeeded, failed, cancelled.
- Step progress list, spinner/progress line, upload progress, retry/backoff notice, reconnecting notice and terminal state.
- API error block: stable code, concise message, next action, trace ID and expandable safe details.
- Advice section: explanation, likely causes, numbered fix steps, retry guidance and support guidance.
- Data table with compact/wide variants, empty/loading/error pages, cursor pagination indicator and selected row.
- JSON/YAML output example with no decoration, plus human-readable table equivalent.
- Warning, blocking finding, success confirmation, destructive action confirmation and expired-cursor recovery message.
- Credential-store unavailable/session-only notice and organization context indicator.

## 5. Required terminal flows

For every flow provide: initial command, each prompt/output, validation and error states, keyboard controls, non-interactive behavior, narrow-terminal adaptation, and final next command. Label illustrative values as sample data.

### A. Login and first run

Design separate but visually consistent paths for `nixora signup` and `nixora login`.

For `nixora signup`, show the explicit command, required account fields, and the two organization branches: create a new organization with the gateway-required organization details, or join an existing organization using an invitation token. Show validation for missing fields and mutually exclusive branch inputs. Passwords and invitation tokens must be masked and never echoed. On success, show a clear account-created/email-verification-pending confirmation, explain that signup does not itself establish a CLI session, and direct the user to complete verification through the documented flow and then run `nixora login`. Include a safe non-interactive example using placeholder values or environment references without exposing literal credentials in command history.

For `nixora login`, show device registration metadata, sign-in prompts and the successful session-storage state. Include the unverified-account rejection state with a direct verification instruction, the active organization returned by the session, and a link/command to `nixora org list` when the account has multiple memberships. The current gateway does not expose organization switching, so do not design an organization selector that claims to switch the active session. Show secure credential storage success and the documented error when secure storage is unavailable; do not show plaintext token storage as a default path. A sign-up shortcut offered during login should direct to `nixora signup` and use that same flow rather than a second registration design.

### B. Init and package preview

Show `nixora init`, project root selection, workload type/environment/provider/runtime questions, workload resolution and local config creation. Then show `nixora deploy --dry-run`: included/excluded file totals, archive estimate, checksum, ignore sources, and prominent warnings for `.env`, dependency folders, oversize bundles and large binaries. Make clear that dry run previews local packaging, not remote deployment planning.

### C. Preflight and deploy

Show preflight states ready, warnings and blocking findings, each with title, why it matters and recommended action. Show source bundle create/upload/verification progression, deployment accepted with ID, live event updates, transient disconnect/reconnect, final success with URL, and terminal failure with trace ID and suggested `nixora explain`/`nixora logs` commands. Include server-side preflight gate behavior in the blocked state.

### D. Status, logs and step detail

Show `nixora deployment list` table, `deployment show`, `status --watch`, `logs --follow`, and a bounded step output screen. Demonstrate a terminal narrow layout and JSON output with progress/error text routed separately to stderr.

### E. Explain

Show `nixora explain dep_...` with deployment/workload/state context, failed step, stable code, safe message, knowledge-base title/explanation, likely causes, ordered fixes, retry/support guidance, trace ID and follow-up commands. Show missing-advice fallback as generic guidance clearly labeled. For `--for-ai`, show compact Markdown/plain-text block ready to paste, explicit statement that source contents and credentials are omitted, and best-effort copy confirmation. Include clipboard-unavailable state where text remains printable.

### F. Rollback and approvals

Show rollback source/target context, immutable target version/config summary, confirmation step, stream progress, success and incompatible-target failure. For approvals show pending list, requester/deadline, binding-current/stale indicator, approve/reject confirmation, server rejection for unauthorized approver or separation-of-duties, and stale approval recovery.

### G. Automation and doctor

Show `--output json` free of banners/spinners on stdout; errors and progress on stderr; `--no-input` missing-value failure; stable exit code examples; `nixora doctor` with API readiness, auth, org, credential store and project packaging checks. Redact tokens, presigned URLs and secret values in every example.

## 6. Content and copy rules

- Write concise, plain-language copy; start errors with what failed, then give the next concrete action.
- Keep stable error codes and trace IDs visually distinct and easy to copy.
- Prefer exact commands in next steps, e.g. `nixora signup`, `nixora login`, `nixora status dep_...`, `nixora logs dep_...`, `nixora explain dep_...`.
- Never display secrets, raw environment values, presigned upload URLs, private source text or secret-scanner matched content.
- Do not promise retries for non-retryable errors; show retry guidance based on API fields.
- Never imply local preflight replaces the gateway's deployment gate.
- State which fields are missing when API data is absent instead of fabricating details.
- Ensure machine-readable examples can be copied without decoration.

## 7. Figma handoff deliverables

Deliver the Figma file with named components, variants, page descriptions, reusable color/type/spacing tokens, annotations for all states, and a command-to-screen index. Add a final coverage checklist mapping every P0/P1/P2 command in the Go plan to at least one normal, empty/loading, and error state as applicable. Mark any unresolved API behavior from the implementation plan as an annotation rather than inventing a UI contract. Do not generate Go source, a website mockup, or gateway API changes.

