# herdr-jira

herdr plugin (Go, Bubble Tea v2) that browses Jira Cloud tickets in a herdr tab. See README.md for behaviour and
`docs/design/states.md` for every screen's exact texts, layout and colours (the UI source of truth).

## Layout

- `cmd/herdr-jira` — subcommands, flags, wiring; side effects go through an injected `environment`
- `internal/config`, `jira`, `filter`, `adf`, `images`, `opener`, `theme`, `herdr` — one concern each, no UI code
- `internal/ui` — Bubble Tea root model; the UI talks to Jira only through the `ui.Jira` interface
- `demo` — the real UI on an in-memory fake Jira with invented data (`go run ./demo`); `vhs demo/demo.tape`
  regenerates `docs/demo.gif`. Not part of the plugin build.

## Conventions

- Dependencies: only the modules already in `go.mod`. Ask before adding a new module; images use the stdlib.
- Jira types only, no provider-neutral layer. Errors are typed (`jira.ErrNoToken`, `ErrUnauthorized`, `APIError`…);
  error texts never contain the token or the Authorization header.
- The plugin pane closes when its process exits: `run` turns every setup error into a screen, never an exit.
- Async work is a `tea.Cmd` on a request slot with a sequence number and a cancellable context; stale responses
  are dropped.
- Platforms: macOS, Linux, Windows. OS differences are chosen from `runtime.GOOS` passed in from `main`
  (`opener.New(goos, …)`, `ui.Config.Platform`) so tests cover every OS; unix-only syscalls live in build-tagged
  files (`internal/herdr/lock_flock.go` vs `lock_ping.go`). Paths outside herdr come from `os.UserConfigDir` /
  `os.UserCacheDir`, injected through `environment`.
- One independent Jira tab per herdr workspace: each `run` listens on its workspace's socket
  (`herdr.SocketPath`, `<state dir>/ws-<id>.sock`) and "already running" applies per workspace only. The
  workspace comes from `HERDR_WORKSPACE_ID`, the action context's `workspace_id`, or the pane id prefix
  (`<workspace>:p<n>`). `toggle` and `open-url` act on that workspace only: focus the answering pane's tab, else
  `plugin pane open … --workspace <id> --focus --env HERDR_JIRA_FOCUS=1`. Nothing is shared between tabs except the
  attachment cache (temp file + rename).
- Style: no comments by default, multiline `if` with braces and a blank line before it, small functions, slices
  over sets, `gofmt`.

## Jira and herdr facts

- Hand-off protocol: one JSON line per request on the workspace socket. `{"op":"ping"}` → `{"pane_id":…}`;
  `{"op":"open","url":…,"from_pane":…}` → `{"pane_id":…}` or `{"error":…}`. A new pane gets the link through
  `HERDR_JIRA_OPEN_URL` / `HERDR_JIRA_FROM_PANE`. `open-url` forwards any URL; the tab decides (toast if not a
  ticket of its site).
- herdr names a plugin tab by number (the manifest pane `title` is ignored), `pane open --focus` does not switch to
  the new tab, and `plugin pane focus` does not switch tabs. So the pane that owns the workspace socket renames its
  tab to `Jira` on start (tab from `pane list`, else `HERDR_TAB_ID`) and runs `tab focus` when `HERDR_JIRA_FOCUS`
  is set; focusing a running pane runs `tab focus` on its tab first.
- `images = "auto"` means preview: inside a herdr pane herdr answers the Kitty graphics query itself, so detection
  says nothing about the outer terminal. The program forces the Kitty protocol for `inline`.
- ADF `media` → attachment: `attrs.alt` is the filename; otherwise the rendered HTML's `data-media-services-id`
  maps the media UUID to an attachment id. `attrs.id` is never an attachment id.
- Unbounded JQL is rejected (400), so a filter with no clause sends `created >= "1970-01-01"`.
- Downloads use `?redirect=false` and the client never follows redirects, so the Authorization header never reaches
  the media host.
- Jira text is untrusted: the client strips control characters from every response body (`internal/jira/clean.go`)
  before decoding; off macOS only images, PDFs and plain text go to the system viewer (`opener.CanPreview`).

## Tests

- `go test ./...`, `go vet ./...` and `gofmt -l .` must be clean before every commit, and so must the cross-compile
  check: `for os in darwin linux windows; do GOOS=$os go build ./... && GOOS=$os go vet ./...; done`.
- External commands (`acli`, `qlmanage`, `open`, `xdg-open`, `rundll32`, `herdr`) are faked with the
  `TestHelperProcess` helper-process pattern or an injected runner; tests assert argv and env.
- The token store is the `jira.TokenStore` interface (`jira.Keyring{}` wraps go-keyring). Tests use an in-memory
  fake or go-keyring's `MockInit`; they never touch the real keyring. `login` reads the terminal through injected
  `isTerminal`/`readHidden` funcs.
- Jira: `httptest.Server` serving JSON from `internal/jira/testdata/` (scrubbed recordings `recorded_*.json` plus
  hand-written edge cases; see its README). Assert method, path, query, body and auth header.
- UI: model `Update` tests with a fake clock and an injectable `after` (no real timers), and `teatest` goldens at
  140×40 with truecolor output. ADF uses its own goldens. Rewrite goldens only for intended changes:
  `go test ./internal/ui ./internal/adf -update`, then review the diff.
- Unix socket tests create their dir with `os.MkdirTemp("", "hj")` (macOS 104-byte socket path limit).

## Public repo hygiene

- Never commit `docs/plans/` (gitignored) or anything user- or company-specific: real Jira hosts, emails, account
  ids, people, project keys, workspace names or absolute home paths. Use neutral sample data (`acme.atlassian.net`,
  `you@example.com`, projects `SHOP`, `BILL`, invented people).
- Before each commit grep the staged files for real hosts, names and home paths (plus a local deny-list of live
  data, kept outside the repo) and expect no hits.
- Commits are GPG-signed; never use `--no-gpg-sign`. Conventional Commits.
- Every push bumps `version` in `herdr-plugin.toml` once and adds a `CHANGELOG.md` section: a push with a feature
  bumps the minor, a push with only fixes the patch (a push with only docs, chores or tests keeps the version).
  A push that bumps the version also pushes a signed tag `vX.Y.Z` on its last commit (`git tag -s`).
