# herdr-jira

Browse your Jira Cloud tickets in a [herdr](https://herdr.dev) tab: filter, search, read and move them to another
status without leaving the terminal.

![herdr-jira demo](docs/demo.gif)

<sub>The recording uses the bundled demo with invented data (`go run ./demo`), not a real Jira site.</sub>

## Features

- **Filters** for assignee, project and status, all multiselect, in one form (`f`).
  Defaults: assigned to me, every project, every status outside the Done category.
- **Search** over summary and description; an exact key (`SHOP-123`) also finds that ticket, and a project key
  (`shop` or `SHOP-`) finds every ticket of that project.
- **Sort** (`s`) by updated, created, priority, due date or key, either order; the date column follows it (created
  age, days until due).
- **Ticket view** with the description (headings, lists, task lists, code, links), comments and attachments.
- **Images** drawn inline with Kitty graphics, or opened in Quick Look / the default viewer / the browser.
- **Status changes**, including transitions that ask for fields (select, text and rich text) and an optional
  comment.
- **One tab per workspace**: each herdr workspace gets its own independent Jira tab.
- **Ticket links**: clicking `https://acme.atlassian.net/browse/SHOP-123` in any herdr pane opens it in the Jira tab.
- macOS, Linux and Windows (Windows is untested, see [Platforms](#platforms)).

Writes are limited to status transitions, plus the fields and the optional comment a transition asks for.
Everything else is read-only.

## Requirements

- herdr 0.9.3 or later
- Go 1.27 or later (the version in `go.mod`): herdr builds the plugin from source when it installs it
- a Jira Cloud site (`*.atlassian.net`)
- a **classic** Atlassian API token (see [Set up](#set-up))
- optional: [acli](https://developer.atlassian.com/cloud/acli/), logged in with `acli jira auth login`, to pick up
  your site and email automatically

## Install

```sh
herdr plugin install Ribas160/herdr-jira
```

herdr clones the repository, shows a preview, runs the manifest's build step (`go build`, which writes
`bin/herdr-jira`, or `bin/herdr-jira.exe` on Windows) and registers the plugin. herdr does not install Go for you;
if the build fails, the install is aborted. Add `--ref v0.3.1` to pin a release and `-y` to skip the confirmation.

The plugin adds a "Jira" tab pane, the `toggle` and `open-url` actions and a link handler for ticket URLs.

```sh
herdr plugin update herdr-jira      # fetch the recorded ref again
herdr plugin uninstall herdr-jira
```

## Set up

### 1. Site and email

If `acli jira auth status` shows the right site, there is nothing to do. Otherwise create `config.toml` in the
plugin's config directory:

```sh
herdr plugin config-dir herdr-jira   # prints the directory
```

```toml
site = "acme.atlassian.net"
email = "you@example.com"
```

Keep settings there, not in the plugin checkout, which herdr manages.

### 2. API token

herdr-jira calls the Jira REST API v3 with your email and an API token. Create a **classic** token at
[id.atlassian.com/manage-profile/security/api-tokens](https://id.atlassian.com/manage-profile/security/api-tokens):
choose "Create API token", not "Create API token with scopes" (scoped tokens only work through the
`api.atlassian.com` gateway, which herdr-jira does not use).

Store it in the system keyring with the plugin's `login` command. The easiest way: open the Jira tab (step 3). Without
a token it shows the exact command, with the binary's full path and your email; run it in any pane, paste the token,
then press `r` in the tab. To run it yourself, find the plugin's install path in the `plugin_root` field of
`herdr plugin list --json` (the one-liner below uses `jq`):

```sh
cd "$(herdr plugin list --json | jq -r '.result.plugins[] | select(.plugin_id == "herdr-jira") | .plugin_root')"
bin/herdr-jira login                          # or: bin/herdr-jira --email you@example.com login
```

On Windows run `bin\herdr-jira.exe login` from that directory.

`login` prompts for the token without echoing it; piped input works too (`bin/herdr-jira login < token.txt`, first
line only). The token goes to the keyring under the service `jira-herdr`, account = your email (macOS Keychain,
Secret Service on Linux, Credential Manager on Windows), replacing any token stored there before. herdr-jira never
writes it to disk or to a log.

### 3. Key binding

Bind the toggle to a key in herdr's `config.toml` (`~/.config/herdr/config.toml`):

```toml
[[keys.command]]
key = "prefix+j"
type = "plugin_action"
command = "herdr-jira.toggle"
description = "toggle Jira"
```

On herdr versions without the `plugin_action` key type, invoke the action through the CLI instead:

```toml
[[keys.command]]
key = "prefix+j"
type = "shell"
command = "herdr plugin action invoke toggle --plugin herdr-jira"
```

`prefix+j` focuses the Jira tab of the current workspace, or opens one there. The toggle never switches to another
workspace's tab; a second Jira tab in the same workspace shows "already running".

## Usage

The list shows the tickets that match the filters, most recently updated first unless you pick another sort with `s`
(created, priority, due date or key; `←` `→` flip a row's order, `enter` applies it). It loads 50 at a time (more as you reach
the end) and refreshes every 60 seconds. On a wide pane (110 columns or more) a preview of the selected ticket sits
next to the list. Filters always apply, to a key search too, and nothing is persisted: every start uses the
defaults.

| Where | Keys |
|---|---|
| List | `↑` `↓` move · `enter` open ticket · `/` search · `f` filters · `s` sort · `t` change status · `o` open in browser · `y` copy ticket URL · `r` refresh · `?` keys · `q` close |
| Search | type text or a key · `enter` keep the text, back to the list · `↓` back to the list · `esc` clear |
| Filters form | `↑` `↓` field · `space` open the field's picker · type on the Search row · `enter` apply all · `ctrl+r` reset to the defaults · `esc` cancel |
| Sort | `↑` `↓` field · `←` `→` direction (newest/oldest, highest/lowest, soonest/latest, A→Z/Z→A) · `enter` apply · `esc` cancel |
| Filter pickers (from the form) | type to filter · `↑` `↓` move · `space` toggle · `enter` apply · `ctrl+r` reset to the default · `esc` cancel |
| Ticket | `1` `2` `3` Description / Comments / Attachments · `↑` `↓` scroll or move · `tab` next image · `enter` open image or attachment · `t` change status · `o` open in browser · `y` copy ticket URL · `r` refresh · `esc` back to the list · `q` close |
| Image viewer | `←` `→` previous / next image · `p` Quick Look (default viewer on Linux and Windows) · `o` open in browser · `esc` back |
| Status change | `↑` `↓` move · `enter` apply · in the fields form: `tab` next field · `↑` `↓` option · `space` or `enter` choose · `ctrl+s` apply · `esc` back |

`j` `k` work like `↓` `↑`, `h` `l` like `←` `→` in the image viewer, and `ctrl+c` closes the tab from anywhere. `y`
copies with OSC 52, so your terminal (and herdr) must allow programs to write the clipboard.

Changing the status: transitions that need fields herdr-jira can fill (select, text, rich text) open a form; a
transition that needs any other required field shows "needs fields in Jira ↗" and opens the ticket in the browser.

Ticket links: the link handler matches `https://<site>.atlassian.net/browse/KEY` (with an optional query or
fragment) printed as plain text in any herdr pane. Clicking one focuses the Jira tab of that workspace (or opens one)
on the ticket, whatever the filters. A ticket on another Jira site shows a notice instead; board URLs with
`?selectedIssue=` are not handled.

## Images

The `images` setting decides how images and attachments open:

| Mode | Behaviour |
|---|---|
| `auto` (default) | same as `preview` |
| `inline` | images drawn in the tab with Kitty graphics, plus a full-pane viewer |
| `preview` | downloaded and opened in Quick Look (macOS) or the default viewer (Linux, Windows); the browser if that fails |
| `browser` | opened in the browser |

`auto` can't detect Kitty graphics: inside a herdr pane herdr answers the graphics query itself, whatever your
outer terminal supports. If your terminal draws Kitty graphics (Kitty, Ghostty, WezTerm, recent iTerm2), set
`images = "inline"`.

Inline mode decodes PNG, JPEG and GIF (first frame); other formats open in the preview or the browser. On Linux and
Windows only images, PDFs and plain text go to the default viewer; any other attachment opens in the browser, in
every mode. Downloads are cached in the plugin's state directory for 7 days and limited to 20 MB each.

## Configuration

Each setting comes from the first source that has it: a flag, then `config.toml`, then acli.

| Flag | `config.toml` key | Default |
|---|---|---|
| `--site` | `site` | `acli jira auth status` |
| `--email` | `email` | `acli jira auth status` |
| `--images` | `images` | `auto` (never from acli) |

The manifest passes no flags, so inside herdr use `config.toml`. herdr sets its directory
(`HERDR_PLUGIN_CONFIG_DIR`); outside herdr the binary reads `herdr-jira/config.toml` in the user config directory
(`~/Library/Application Support`, `$XDG_CONFIG_HOME` or `~/.config`, `%AppData%`).

Colours follow herdr's default theme (catppuccin mocha) with your `[theme.custom]` overrides from herdr's
`config.toml`; herdr's other built-in themes are not supported yet.

## Platforms

| | macOS | Linux | Windows |
|---|---|---|---|
| binary | `bin/herdr-jira` | `bin/herdr-jira` | `bin/herdr-jira.exe` |
| browser | `open` | `xdg-open` | `rundll32 url.dll,FileProtocolHandler` |
| preview | Quick Look (`qlmanage -p`) | `xdg-open` (images, PDF, plain text) | default app (images, PDF, plain text) |
| token | login Keychain | Secret Service over D-Bus | Credential Manager |

Windows is untested: the code builds and its tests pass for Windows, but nobody has run the plugin in herdr on
Windows yet. Reports are welcome.

## Troubleshooting

- **"Token rejected … (401 Unauthorized)"**: the token is wrong, revoked or a scoped token. Create a *classic* token,
  store it again with `login` (it replaces the old one) and press `r`.
- **"Jira site not configured"**: acli is not logged in and there is no `config.toml`. Create one in
  `herdr plugin config-dir herdr-jira` (see [Set up](#1-site-and-email)) and press `r`.
- **"Can't start herdr-jira"** on Linux: the token is read from the Secret Service over D-Bus; a session without one
  (GNOME Keyring, KWallet, KeePassXC…) can't store or read it. The same screen reports a `config.toml` that is not
  valid TOML or has an unknown `images` value.
- **Images open in a viewer instead of the tab**: that is the `auto` default; set `images = "inline"` if your
  terminal supports Kitty graphics.
- **Install fails at the build step**: install Go 1.27 or later and make sure `go` is on the `PATH` herdr runs with.
- **Anything else**: `herdr plugin log list --plugin herdr-jira` shows the plugin's command logs.

## Try the UI without Jira

```sh
git clone https://github.com/Ribas160/herdr-jira.git
cd herdr-jira
go run ./demo
```

The demo runs the real UI against an in-memory fake Jira with invented tickets: filters, search and status changes
work, nothing leaves your machine, and "open in browser" or "preview" do nothing.

## Development

```sh
go build -o bin/herdr-jira ./cmd/herdr-jira
herdr plugin link "$PWD"        # use the checkout as the plugin; link does not run the build step
go test ./...
go vet ./...
gofmt -l .
go test ./internal/ui ./internal/adf -update   # rewrite golden files after an intended UI change
for os in darwin linux windows; do GOOS=$os go build ./... && GOOS=$os go vet ./...; done
vhs demo/demo.tape              # regenerate docs/demo.gif (needs vhs)
```

Rebuild `bin/herdr-jira` after every change to a linked checkout.

- `cmd/herdr-jira`: subcommands (`run`, `toggle`, `open-url`, `login`), flags and wiring
- `internal/config`: settings precedence, config file, acli parsing
- `internal/jira`: REST client, keyring token store, typed errors
- `internal/filter`: filters to JQL
- `internal/adf`: Atlassian Document Format to styled lines and image references
- `internal/images`, `internal/opener`: image modes, download cache, per-platform preview and browser
- `internal/theme`: herdr theme to palette
- `internal/herdr`: herdr CLI wrapper, per-workspace socket hand-off, `toggle` and `open-url`
- `internal/ui`: the Bubble Tea app
- `demo`: the fake Jira behind `go run ./demo` and the VHS tape for the GIF
- `docs/design/states.md`: every screen's texts, layout and colours

## License

MIT, see [LICENSE](LICENSE).
