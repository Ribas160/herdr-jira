# herdr-jira

A [herdr](https://herdr.dev) plugin that browses Jira Cloud tickets in a herdr tab. List and filter your tickets,
read a ticket's description, comments and attachments (images included), and move it to another status, without
leaving the terminal. A ticket URL printed in any pane (`https://acme.atlassian.net/browse/SHOP-123`) opens in the
workspace's Jira tab when you click it.

Writes are limited to status transitions, plus the fields and the optional comment a transition asks for.
Everything else is read-only.

## Requirements

- macOS or Linux; Windows builds and passes the tests but is untested in herdr (see [Platforms](#platforms))
- herdr 0.9.3 or later
- Go 1.27 or later, to build the binary
- a Jira Cloud site (`*.atlassian.net`)
- your site and email, from [acli](https://developer.atlassian.com/cloud/acli/) (`acli jira auth login`) or from the
  config file below
- a **classic** Atlassian API token in the system keyring (stored with `herdr-jira login`)

## Install

```sh
git clone https://github.com/Ribas160/herdr-jira.git
cd herdr-jira
go build -o bin/herdr-jira ./cmd/herdr-jira
herdr plugin link "$PWD"
```

`herdr plugin link` does not run the manifest's `[[build]]` step: build the binary first, and again after every
update. The plugin adds a "Jira" tab pane, the `toggle` and `open-url` actions and a link handler for ticket URLs.

Bind the toggle to a key in `~/.config/herdr/config.toml`:

```toml
[[keys.command]]
key = "prefix+j"
type = "shell"
command = "herdr plugin action invoke toggle --plugin herdr-jira"
```

`prefix+j` focuses the Jira tab of the current workspace, or opens a new one there. Each workspace has its own,
independent Jira tab (filters, selection and loaded tickets are not shared), and the toggle never switches to
another workspace's tab. A second Jira tab in the same workspace shows "already running". Only the attachment cache
is shared between tabs.

## Jira access

### Site and email

Each setting is taken from the first source that has it:

1. a flag: `--site acme.atlassian.net`, `--email you@example.com`
2. `config.toml` in `$HERDR_PLUGIN_CONFIG_DIR` (set by herdr; outside herdr `herdr-jira/config.toml` in the user
   config directory: `~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` or `~/.config` on Linux,
   `%AppData%` on Windows)
3. `acli jira auth status` (`Site:` and `Email:`)

If acli is logged in to the right site, no configuration is needed. Otherwise create the config file:

```toml
site = "acme.atlassian.net"
email = "you@example.com"
images = "auto"
```

All keys are optional. `images` never comes from acli. The committed manifest passes no flags, so the config file
is the place for these settings when the plugin runs inside herdr.

### API token

herdr-jira calls the Jira REST API v3 with Basic auth (email + API token). Create a **classic** token at
[id.atlassian.com/manage-profile/security/api-tokens](https://id.atlassian.com/manage-profile/security/api-tokens):
"Create API token", not "Create API token with scopes" (scoped tokens only work through the `api.atlassian.com`
gateway, which is not supported). Store it with the plugin's `login` command:

```sh
bin/herdr-jira --email you@example.com login
```

`login` prompts for the token without echoing it, which keeps it out of your shell history and the screen; piped
input works too (`… login < token.txt`, first line only). It saves the token in the system keyring under the service
`jira-herdr`, account = your email, replacing any token stored there before:

- macOS: the login Keychain. A token stored earlier with
  `security add-generic-password -s jira-herdr -a you@example.com -w` keeps working.
- Linux: the Secret Service (GNOME Keyring, KWallet, KeePassXC…) over D-Bus; a session without one can't store or
  read the token.
- Windows: the Credential Manager.

Without `--email`, `login` uses the email from the config file or acli, like the tab does. The token is read at
runtime only; it is never logged or written to disk by herdr-jira. A missing or rejected token shows a screen with
the exact `login` command (the binary's full path and your email); press `r` there after storing it. A token that is
rejected later, on a refresh, brings back the same screen.

Other setup problems show a "Can't start herdr-jira" screen with the reason and `r` to retry, for example a
`config.toml` that is not valid TOML or has an unknown `images` value, or a keyring that can't be read (a Linux
session without a Secret Service). Problems that don't stop the tab, such as an unreadable herdr theme, appear as a
red line above the key hints at startup.

## Using it

- The list shows tickets matching three filters, all multiselect: **assignee** (default: me; also people and
  Unassigned), **project** (default: all) and **status** (default: every status outside the Done category). `/`
  searches the summary and description; an exact key (`SHOP-123`) also matches that ticket. The filters always
  apply, to a key search too. Nothing is persisted: every start uses the defaults.
- The list loads 50 tickets at a time (more as you reach the end) and refreshes every 60 seconds.
- `enter` opens a ticket: `1` Description, `2` Comments, `3` Attachments.
- `t` changes the status. Transitions that need fields show a form for select, text and rich-text fields; any
  other required field type opens the ticket in the browser instead.
- `o` opens the ticket (or the selected attachment) in the browser, `y` copies the ticket URL. Copying uses OSC 52:
  your terminal (and herdr) must allow programs to write the clipboard.

### Keys

`?` in the tab lists every key.

- **List:** `↑` `↓` move · `enter` open ticket · `/` search · `esc` clear the search · `a` assignee · `p` project ·
  `s` status · `t` change status · `o` open in browser · `y` copy ticket URL · `r` refresh · `q` close
- **Search:** type text or a key · `enter` or `↓` keep the text, back to the list · `esc` clear
- **Filter pickers:** type to filter · `↑` `↓` move · `space` toggle · `enter` apply · `ctrl+r` reset to the
  default · `esc` cancel
- **Ticket:** `1`–`3` section · `↑` `↓` scroll or move · `tab` next image · `enter` open image or attachment ·
  `t` change status · `o` open in browser · `y` copy ticket URL · `r` refresh · `esc` back to the list · `q` close
  the tab
- **Image viewer:** `←` `→` previous / next image · `p` Quick Look (the default viewer on Linux and Windows) ·
  `o` open in browser · `esc` back
- **Status change:** `↑` `↓` move · `enter` apply the transition · in the fields form: `tab` next field · `↑` `↓`
  move between options · `space` or `enter` choose · `ctrl+s` apply with fields · `esc` back / cancel

`j` `k` work like `↓` `↑` (list and ticket), `h` `l` like `←` `→` (image viewer); `ctrl+c` closes the tab from
anywhere.

### Ticket links

The link handler matches `https://<site>.atlassian.net/browse/KEY` URLs (with a query or fragment) printed as
plain text in any herdr pane. Clicking one focuses the Jira tab of the clicked pane's workspace (or opens one there)
on that ticket, whatever the filters.
A ticket on another Jira site shows `Ticket is on another Jira site (<host>)`; any other URL the handler passes on
shows `✗ Ticket link not recognised`. Board URLs with `?selectedIssue=` are not handled.

## Images

`images` (flag `--images` or the config file) sets how images and attachments open:

| Mode | Behaviour |
|---|---|
| `auto` (default) | same as `preview` |
| `inline` | images drawn in the tab with Kitty graphics, plus a full-pane viewer |
| `preview` | downloaded and opened in Quick Look (macOS) or the default viewer; the browser if that can't start |

On Linux and Windows the default viewer is whatever program the system opens the file with, so only passive types go
there: images (not SVG), PDFs and plain text. Every other attachment (scripts, installers, archives, HTML…) opens
in the browser instead, whatever the mode.
| `browser` | opened in the browser |

`auto` can't pick `inline` by itself: inside a herdr pane the Kitty graphics query is answered by herdr, not by
your outer terminal, so a program can't tell whether the terminal draws images. If your terminal supports Kitty
graphics (Kitty, Ghostty, WezTerm, recent iTerm2), set `images = "inline"`.

Inline mode decodes PNG, JPEG and GIF (first frame); other formats (WebP, for example) and non-image files open in
the preview or the browser. Downloads go to `cache/` in the plugin's state directory, are limited to 20 MB and are
removed after 7 days. The Quick Look window does not take keyboard focus: click it before `space` or `esc` close it.

## Platforms

herdr-jira runs wherever herdr does. What differs per platform:

| | macOS | Linux | Windows |
|---|---|---|---|
| browser | `open` | `xdg-open` | `rundll32 url.dll,FileProtocolHandler` |
| preview | Quick Look (`qlmanage -p`) | `xdg-open` (images, PDF, plain text only) | the default app (images, PDF, plain text only) |
| token | login Keychain | Secret Service over D-Bus | Credential Manager |

A preview counts as failed (and the browser opens instead) only when the viewer can't start or exits with an error
within a second.

Windows is untested: the code builds for Windows and its tests pass, but nobody has run the plugin in herdr on
Windows yet. The manifest starts `bin/herdr-jira`, which `go build` writes without the `.exe` extension; on Windows
build `bin/herdr-jira.exe` (`go build -o bin/herdr-jira.exe ./cmd/herdr-jira`) and expect to adjust the manifest's
commands if herdr does not find it. herdr sets the plugin's state and config directories; outside herdr the state directory (one socket
per workspace and the image cache) is `herdr-jira` in the user cache directory (`~/Library/Caches`, `$XDG_CACHE_HOME`
or `~/.cache`, `%LocalAppData%`). The cache directory is private to you (0700, files 0600) where the file system has
unix permissions.

## Theme

Colours follow herdr's catppuccin mocha theme with your `[theme.custom]` overrides from herdr's `config.toml` (or
`$HERDR_CONFIG_PATH`). herdr's other built-in themes are not supported yet: whatever `[theme] name` says, the base
palette is mocha.

## Development

```sh
go test ./...
go vet ./...
gofmt -l .
go test ./internal/ui ./internal/adf -update   # rewrite the golden files after an intended change
for os in darwin linux windows; do GOOS=$os go build ./... && GOOS=$os go vet ./...; done
```

- `cmd/herdr-jira` — subcommands (`run`, `toggle`, `open-url`, `login`), flags and wiring
- `internal/config` — settings precedence, config file, acli parsing
- `internal/jira` — REST client, keyring token store, typed errors, endpoints
- `internal/filter` — filters → JQL
- `internal/adf` — Atlassian Document Format → styled lines and image references
- `internal/images`, `internal/opener` — image modes, download cache, decoding, per-platform preview and browser
- `internal/theme` — herdr theme → palette
- `internal/herdr` — herdr CLI wrapper, socket hand-off, `toggle` and `open-url`
- `internal/ui` — the Bubble Tea app
- `docs/design/states.md` — every screen's texts, layout and colours

## License

MIT, see [LICENSE](LICENSE).
