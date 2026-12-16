# herdr-jira UI states

Source: approved interactive design (private), 24 states.
This file is the in-repo source of truth for texts, layout and colours. Golden tests cover every state below.
Sample data is neutral (site `acme.atlassian.net`, invented people and projects); the real screens show the user's site, names and tickets.

## Palette (catppuccin mocha, herdr default)

| Token | Hex | Use |
|---|---|---|
| panel | `#1e1e2e` | pane background, overlay background |
| mantle | `#181825` | herdr chrome (not drawn by us), code block bg, comment textarea bg |
| crust | `#11111b` | overlay backdrop (62 % over the pane) |
| selection | `#313244` | selected row, active section tab, focused search line, dividers, skeleton bars, image cards |
| border | `#45475a` | boxes, left bar of code blocks and quotes, image card on a selected comment, textarea border |
| text | `#cdd6f4` | primary text |
| subtext | `#a6adc8` | to-do category, inactive section tabs, descriptions, box texts, quotes |
| dim | `#9399b2` | keys, secondary text, hints, unchecked boxes, placeholders |
| blue | `#89b4fa` | title, in-progress category, Low priority, actionable hints, links, mentions, overlay border, `▣` `↗` icons |
| green | `#a6e3a1` | done category, checked boxes, chosen radio, success toast |
| red | `#f38ba8` | Highest priority, errors, required `*`, error box border, failure toast |
| yellow | `#f9e2af` | Medium priority, `asks for <field>` note, rate limit status |
| peach | `#fab387` | High priority, inline code, code blocks, commands, text/key summary items |
| mauve | `#cba6f7` | ADF headings |
| teal | `#94e2d5` | labels |
| error banner bg | `#3b2533` | refresh-failed banner, "needs fields only Jira can edit" box, detail error |

## Glyphs

- Status category dot `●`: to do (`new`) subtext · in progress (`indeterminate`) blue · done green. Status names take the colour of their category.
- Priority: `⇈ Highest` red · `↑ High` peach · `= Medium` yellow · `↓ Low` blue · `⇊ Lowest` dim · unknown → the name in dim (Lowest and unknown are not on the design page, same style)
- Counts on row line 2: comments `✎ 6`, attachments `▣ 3` (shown also when 0)
- Attachments: `▣` image · `▤` other file. Browser `↗`, from link `↩`, transition cursor `▸`, arrow `→`
- Checkboxes `[x]` green / `[ ]` dim; radio `(•)` green / `( )` dim; required `*` red
- Status line: `↻` refresh, `⠹` spinner (braille spinner frames), `✗` error, `✓` success

## Frame

herdr draws the sidebar (workspaces such as `shop`, `billing`, `payments`; agents), the tab bar (`1 claude  2 shell  3 MRs  4 Jira`, active tab blue with crust text) and the pane border titled `herdr-jira`. Nothing of it is drawn by us.

Every screen ends with the footer: a `selection` divider line, then the hints (dim). On every screen except the list the hints start with `esc back` (blue) + ` · `. A toast line (colour per toast) sits right above the footer while present; the next navigation clears it.

Overlays (filters form, pickers, sort, transition picker, fields form) are centred boxes ≈ 80 cols wide on panel bg with a blue border and the title on the border (blue); everything behind them is dimmed with the crust backdrop; the footer shows the overlay's hints.

## Sample data

Me = `Alice M`. People: `Bob K`, `Carol N`, `Dave L`.
Projects: `SHOP Shop`, `BILL Billing`, `PAY Payments`, `OPS Operations`.
Statuses (name → category): To Do → to do · Blocked → to do · In Progress → in progress · In Review → in progress · QA → in progress · Done → done · Cancelled → done.

| Key | Title | Type | Priority | Status | Assignee | Reporter | Updated | Created | ✎ | ▣ | Labels | Sprint | Parent |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| SHOP-1182 | Add availability filter to product search | Story | High | In Progress | Alice M | Bob K | 2h · 2 hours ago | 3 days ago | 6 | 3 | search api | Shop 24 | SHOP-1100 Search v2 |
| BILL-877 | Order totals not recalculated after coupon removal | Bug | Highest | In Review | Alice M | Carol N | 5h · 5 hours ago | 4 days ago | 11 | 2 | billing coupons | Billing 18 | – |
| PAY-341 | Retry failed card refunds from the admin panel | Task | Medium | To Do | Alice M | Dave L | 1d · 1 day ago | 1 week ago | 2 | 0 | refunds | Payments 31 | – |
| SHOP-1175 | Index product bundles in Elasticsearch | Story | Medium | Blocked | Alice M | Bob K | 2d · 2 days ago | 2 weeks ago | 4 | 1 | search | Shop 24 | SHOP-1100 Search v2 |
| OPS-96 | Rotate staging database credentials | Task | Low | QA | Alice M | Carol N | 3d · 3 days ago | 2 weeks ago | 1 | 0 | security | – | – |
| BILL-861 | Show delivery estimate in the order summary | Story | Medium | In Progress | Bob K | Alice M | 4h · 4 hours ago | 5 days ago | 3 | 1 | billing | Billing 18 | – |
| SHOP-1190 | Product search returns archived products | Bug | High | To Do | – (Unassigned) | Dave L | 6h · 6 hours ago | 6 hours ago | 0 | 1 | search | – | – |
| PAY-330 | Add idempotency key to wallet top-up | Story | High | Done | Alice M | Dave L | 1d · 1 day ago | 3 weeks ago | 5 | 0 | wallet | Payments 30 | – |
| SHOP-1160 | Remove legacy price API endpoints | Task | Low | Cancelled | Alice M | Bob K | 5d · 5 days ago | 1 month ago | 2 | 0 | cleanup | – | – |
| OPS-101 | Alert on Elasticsearch heap above 85% | Task | Medium | In Review | Carol N | Alice M | 1d · 1 day ago | 4 days ago | 1 | 0 | monitoring | – | – |

Description excerpts (preview, plain description):
- SHOP-1182: `Customers filter by stock in the mobile app, but product search ignores availability. Add an availability filter to /v2/search…`
- BILL-877: `Removing a coupon keeps the discounted total until the page reloads. The totals service is called before the coupon is detached.`
- PAY-341: `Support needs a retry button for refunds that failed with a gateway timeout, instead of asking developers to rerun them.`
- SHOP-1175: `Bundles are missing from search results. Blocked until the bundle pricing API is released.`
- OPS-96: `Quarterly rotation of the staging MySQL credentials and the matching Kubernetes secrets.`
- BILL-861: `Show the delivery estimate for the selected warehouse under the order total.`
- SHOP-1190: `Archived products appear in search results when the query matches their old SKU.`
- PAY-330: `Double taps created two top-ups. The endpoint now accepts an Idempotency-Key header.`
- SHOP-1160: `Superseded by the price service migration.`
- OPS-101: `Add a Grafana alert for the search Elasticsearch cluster heap usage.`

## List screens

Header (all list screens):
```
Jira  acme.atlassian.net · Alice M                                              ↻ updated 12s ago · every 60s
/ search key, summary or description…                                          <search hint>
assignee me  project all  status not done                                              f filters  s sort
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
```
- `Jira` blue bold; `site · display name` dim; status right, dim by default.
- Search line: `/` blue, then the input (placeholder dim); the line has selection bg while focused. Right hint (dim): empty without text, `summary · description` for text, `exact key · summary · description` when the text is a full key (`^[A-Za-z][A-Za-z0-9_]+-\d+$`), `project · summary · description` when the text is the key of a loaded project, with or without a trailing `-` (`ms`, `MS-`).
- Summary line: items separated by ≈ 2 spaces, key dim, value text colour. Items: `assignee` (`me`, `unassigned`, names joined `, `; empty → `any`), `project` (keys joined `, `; empty → `all`), `status` (`not done` default; empty → `any`; names joined `, `). Lists longer than 3 entries show the first two + ` +N` (`To Do, Blocked +3`). Search adds a peach item: `text “coupon”`, for a full key `key SHOP-1175 or text “shop-1175”`, for a project key `project SHOP or text “shop”` (keys upper-cased, text as typed, curly quotes). Right: `f filters  s sort` (blue).
- Divider in selection colour.

### 1. List (default)

```
● SHOP-1182  Add availability filter to product search    In Progress  ↑ High       2h │ SHOP-1182  ● In Progress
             Story · SHOP Shop · Alice M                  ✎ 6   ▣ 3                   │ Add availability filter to product
● BILL-877   Order totals not recalculated after coupon … In Review    ⇈ Highest    5h │ search
             Bug · BILL Billing · Alice M                 ✎ 11  ▣ 2                   │ Type      Story
● PAY-341    Retry failed card refunds from the admin pa… To Do        = Medium     1d │ Priority  ↑ High
             Task · PAY Payments · Alice M                ✎ 2   ▣ 0                   │ Project   SHOP Shop
● SHOP-1175  Index product bundles in Elasticsearch       Blocked      = Medium     2d │ Assignee  Alice M
             Story · SHOP Shop · Alice M                  ✎ 4   ▣ 1                   │ Reporter  Bob K
● OPS-96     Rotate staging database credentials          QA           ↓ Low        3d │ Updated   2 hours ago
             Task · OPS Operations · Alice M              ✎ 1   ▣ 0                   │ Customers filter by stock in …
                                                                                       │
showing 5 of ~5 · sort: updated, newest first                                         │ enter open · t status · o browser · y copy url
↑↓ move · enter open · / search · f filters · s sort · t status · o browser · y copy url · r refresh · ? help · q close
```

- Rows: two lines, padding 1 col left. Line 1: `●` in the category colour, key dim (≈ 10 cols), title (truncated with `…`), status in the category colour (≈ 13 cols), priority glyph + name in the priority colour (≈ 11 cols), date short form dim, right-aligned (≈ 4 cols): the updated age, the created age when sorted by created, or the days until the due date when sorted by due date (`3d`, `0d` today, `-2d` red when overdue, `–` none). Line 2 (dim): under the title `<type> · <project key> <project name> · <assignee or Unassigned>` (truncated), then `✎ N` under the status column and `▣ N` next to it.
- Selected row: selection bg on both lines, bold title.
- Order: the sort (`s`), by default updated, newest first. Default filter = assignee me, all projects, status not done.
- Count line under the rows (dim): `showing N of ~M · sort: <field>, <direction>` (`~M` = approximate count; `sort: updated, newest first` by default).
- Preview (right, ≈ 50 cols, left border in selection colour, 2 cols gap): `KEY` dim + `● Status` (category colour); bold title (wraps); grid with dim labels (≈ 11 cols) `Type` · `Priority` (priority colour) · `Project` (`SHOP Shop`) · `Assignee` · `Reporter` · `Updated` (long form; `Created` when sorted by created, `Due` (`in 3 days`, `today`, `2 days late` red, `–`) when sorted by due date); description excerpt (subtext, wraps); bottom line `enter open · t status · o browser · y copy url` (blue). No preview below 110 columns.
- Hints: `↑↓ move · enter open · / search · f filters · s sort · t status · o browser · y copy url · r refresh · ? help · q close`

### 2. Search

Search line focused (selection bg) with `coupon`; right hint `summary · description`; summary adds `text “coupon”` (peach).
One row: `● BILL-877  Order totals not recalculated after coupon removal  In Review  ⇈ Highest  5h`, preview shows BILL-877. Count `showing 1 of ~1 · sort: updated, newest first`.
Hints: `type search · enter keep · esc clear · ↓ list`

### 3. Key search

Search line focused with `shop-1175`; right hint `exact key · summary · description`; summary adds `key SHOP-1175 or text “shop-1175”` (peach).
One row: SHOP-1175 (`Blocked`), preview shows it. Hints as Search.

Project key search (not drawn): `ms` or `MS-` where `MS` is a loaded project matches every ticket of that project
plus the text matches, inside the other filters (`project = "MS" OR summary ~ … OR description ~ …`). Right hint
`project · summary · description`, summary `project MS or text “ms”`. Its empty state's second dim line is
`MS tickets may exist outside these filters: they always apply`. A word that is not a loaded project key stays a
text search (Jira rejects a query naming an unknown project), and projects that load after the search was typed
reload the list.

### 4. Key outside filters

Search line focused with `SHOP-1190` (unassigned, so outside `assignee me`). Summary adds `key SHOP-1190 or text “SHOP-1190”`. Body is the empty state, centred:
```
No tickets                                                                     (bold)
Nothing matches: assignee me · project all · status not done · key SHOP-1190 or text “SHOP-1190”   (dim)
SHOP-1190 may exist outside these filters: they always apply                  (dim)
f change filters · / search · esc clear search                                (blue)
```
Hints as Search.

### 5. Loading

Header status `⠹ loading…` (blue). Body: `⠹ Loading tickets · assignee me · project all · status not done` (blue), then 6 skeleton rows, each two selection-coloured bars (second at 60 % opacity), widths 62/38, 70/44, 55/30, 66/40, 58/35, 64/42 % of the list width. The filter line is the summary items joined with ` · ` (`<key> <value>`).
Hints as List.

### 6. Empty

Search text `invoice pdf` (not focused). Centred:
```
No tickets                                                                     (bold)
Nothing matches: assignee me · project all · status not done · text “invoice pdf”   (dim)
f change filters · / search · esc clear search                                (blue)
```
Hints as List.

### 7. Refresh failed

Header status `✗ refresh failed · data from 3m ago` (red). Banner under the divider, error banner bg, red text:
`✗ Refresh failed: Jira did not answer within 15s (acme.atlassian.net). Showing the list from 3 min ago.` + right `r retry` (text colour). The list stays below the banner.

## Filters form (`f`)

Overlay over the list, dim backdrop, blue border, title on the border `Filters`, 72 cols wide:
```
▸ Assignee  me                                          space pick
  Project   all
  Status    not done
  Search    none

─────
enter apply   esc cancel   ctrl+r reset                 (blue)
```
- Rows: cursor `▸ ` blue on the focused row, label (10 cols) dim, bold text colour when focused; value in text
  colour, the same text as the summary line (`me`, `all`, `not done`, lists of 3+ as `A, B +N`). The focused pick
  row ends with `space pick` (key blue, word dim).
- `↑↓` moves between rows. `space` on Assignee, Project or Status opens that picker (below) on the form's
  draft; its `enter` writes the draft and returns to the form, `esc` returns unchanged. Nothing
  reloads until the form applies.
- `Search` is the only text field: focused, it shows its raw text with a block cursor and takes every key (spaces,
  letters, `q`, `f`), at most 100 characters; unfocused it shows `none` or `“text”`. Paste goes there only when it is
  focused. Other letters on pick rows do nothing.
- `enter` applies all four at once (search trimmed, the `/` box shows the new text) and reloads only when the query
  changed; `esc` drops the draft; `ctrl+r` resets the draft to the defaults (assignee me, all projects, not done, no
  search), applied on `enter`.
- Hints: `↑↓ field · space pick · enter apply · ctrl+r reset · esc cancel`; on the Search row
  `type search · ↑↓ field · enter apply · ctrl+r reset · esc cancel`.

## Sort (`s`)

Overlay, title `Sort`, 60 cols wide, one row per field; the cursor starts on the current sort:
```
▸ ● Updated    ‹ newest first ›
  ○ Created      newest first
  ○ Priority     highest first
  ○ Due date     soonest first
  ○ Key          A→Z

─────
↑↓ field   ←→ direction   enter apply   esc cancel        (blue)
```
- Rows: `▸ ` (blue) on the cursor row; `●` (blue) marks the sort that is applied now, `○` (dim) the others; label 11
  cols (text colour, bold on the cursor row); then the row's order: on the cursor row `‹ order ›` (arrows blue, text
  colour), elsewhere subtext indented by two columns so the orders line up.
- Orders: Updated / Created `newest first` · `oldest first`; Priority `highest first` · `lowest first`; Due date
  `soonest first` · `latest first`; Key `A→Z` · `Z→A`. A row shows its first order, the current sort its own.
- `↑↓` (`k` `j`) moves between fields; `←` / `→` (`h` / `l`) flip the cursor row's order (only shown, nothing
  applied); `enter` applies the cursor row with its order, closes the menu and reloads (no reload when it is
  already the sort); `esc` closes unchanged. Every other key is swallowed.
- Sorting is server-side (`ORDER BY <field> <dir>, updated DESC`; plain `ORDER BY updated DESC|ASC` for Updated):
  pages of 50 only stay ordered that way. First orders: Updated, Created, Priority descending (Jira orders priority by
  its configured sequence, not by name); Due date (empty last) and Key ascending.
- The count line names the sort: `sort: <field>, <order>` (`sort: priority, lowest first`).
- The sort is not a filter: it is not in the summary line, and `ctrl+r` in the filters form keeps it. Not persisted.
- Hints: `↑↓ field · ←→ direction · enter apply · esc cancel`.

## Filter pickers (from the filters form)

Overlay layout (title on the border: `Assignee`, `Project`, `Status`):
```
search <hint>█                                       (search dim, hint dim, text-coloured block cursor)
SELECTED                                             (dim bold, only when something is selected)
[x] <dot> <label>                         <note>     (cursor row: selection bg)
<REST LABEL>                                         (dim bold)
[ ] <dot> <label>                         <note>
<note line>                                          (dim)
─────
enter apply   esc cancel   ctrl+r reset              (blue)
```
- Selected entries are pinned in SELECTED above the rest; `[x]` green, `[ ]` dim, row note dim. The dot exists only in the Status picker.
- Hints: `type search · ↑↓ move · space toggle · enter apply · ctrl+r reset · esc cancel`

### 8. Assignee picker

Search hint `type a name to find people`.
```
SELECTED
[x] Me · Alice M                     you
PEOPLE · type to search all users
[ ] Unassigned                       assignee is empty
[ ] Bob K
[ ] Carol N
[ ] Dave L
Default: Me · ctrl+r restores it
```
Note: `Default: Me · ctrl+r restores it` while anything is selected, `Nothing selected = any assignee` when nothing is. `ctrl+r` → `[Me]`.

### 9. Project picker

No search hint. Nothing selected by default, so no SELECTED group:
```
ALL PROJECTS
[ ] SHOP  Shop
[ ] BILL  Billing
[ ] PAY  Payments
[ ] OPS  Operations
Nothing selected = all projects (default)
```
Note with a selection: `Nothing selected = all projects`. `ctrl+r` → nothing selected.

### 10. Status picker

No search hint. Default = every not-done status shown checked:
```
SELECTED
[x] ● To Do                          To Do category
[x] ● Blocked                        To Do category
[x] ● In Progress                    In Progress category
[x] ● In Review                      In Progress category
[x] ● QA                             In Progress category
ALL STATUSES
[ ] ● Done                           Done category
[ ] ● Cancelled                      Done category
Default: every status outside the Done category (new statuses included)
```
- Dot in the status's category colour; note `<Category> category` (`To Do`, `In Progress`, `Done`).
- Toggling any entry turns the default into an explicit list; note `Custom selection · ctrl+r back to not done`; nothing selected → `Nothing selected = any status`. `ctrl+r` → default.

## Detail (`enter`)

Header (all sections):
```
● In Progress  SHOP-1182  Add availability filter to product search                         updated 2 hours ago
Story · ↑ High · SHOP Shop · assignee Alice M · reporter Bob K · labels search api
[1 Description]  2 Comments 6   3 Attachments 3
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
```
- Line 1: `● Status` category colour, key dim, title bold (truncated), `updated <long>` dim right.
- Line 2 dim; priority in its colour, labels teal.
- Section tabs: active = selection bg, blue, bold; inactive subtext; count badge dim (none on Description).
- Hints (all sections): `esc back · 1-3 section · ↑↓ scroll · enter image · t status · o browser · y copy url · r refresh`

### 11. Description

Left column (≈ 38 cols): `DETAILS` (dim bold), then grid with dim labels (≈ 11 cols):
```
Status    ● In Progress          (category colour)
Type      Story
Priority  ↑ High                 (priority colour)
Assignee  Alice M
Reporter  Bob K
Sprint    Shop 24                (row only when the site has a sprint field)
Parent    SHOP-1100 Search v2
Labels    search api             (teal)
Created   3 days ago
Updated   2 hours ago

t change status                  (blue)
```
Right (rest of the width, 3 cols gap): `DESCRIPTION` (dim bold), then the ADF body:
```
## Context                                                                   (mauve bold)
Customers filter by stock in the mobile app, but product search ignores availability. Add an
availability filter to /v2/search and return counts per value in the facets.  (availability, /v2/search peach)
## Acceptance criteria                                                       (mauve bold)
[x] values in_stock, preorder, out_of_stock                                  ([x] green, values peach)
[x] facet counts per value
[ ] uses branch stock from inventory-api                                     ([ ] dim, inventory-api peach)
▏GET /v2/search?q=iphone&availability=in_stock                               (code block: mantle bg, border-coloured left bar, peach)
Error seen on checkout after filtering:
▣ checkout-error.png · 1280×720 · enter preview                              (image card)
Spec: Search API v2 acme.atlassian.net/wiki/x/AbC12                          (link text blue underlined, URL dim)
```
- Image card (Quick Look / browser modes): selection bg, `▣` blue, `name · W×H · ` text, action blue: `enter preview` (Quick Look) or `enter open in browser` (browser).
- Inline mode: the image itself, placed at its aspect ratio (≈ 57 cols × 13 rows here, at most 20 rows), then the caption `checkout-error.png · 1280×720 · enter full size` (dim).
- Other tickets show their plain description (text colour).
- `↑↓` scrolls, `tab` moves the focus between images; `enter` opens the focused image.

### 12. Comments

```
6 comments · newest first                                                     (dim)
Bob K · 1h ago                                                                (selected comment: selection bg block)
Facet counts look right on staging. One issue: preorder items show as out of stock in the mobile app, screenshot below.
▣ mobile-preorder.png · 750×1334 · enter preview                              (image card, border bg on the selected comment)
Alice M · 3h ago · edited
Pushed the availability facet to staging. @Bob K can you check the counts?   (availability peach, @Bob K blue)
Carol N · 1d ago
▏uses branch stock from inventory-api                                         (quote: border-coloured left bar, subtext)
Use /v3/branches/{id}/stock. The v2 endpoint goes away next sprint.          (path peach)
Bob K · 2d ago
Attached the checkout error we saw on staging.
↓ 2 more comments                                                             (dim)
```
- Author bold, ` · <ago>` and ` · edited` dim. Comments are indented 1 col and separated by one empty row.
- Inline mode: the image (≈ 14 cols × 10 rows for the portrait screenshot) with the caption `mobile-preorder.png · 750×1334 · enter full size` (dim) to its right, bottom-aligned.
- Past 100 comments: `N older comments · o browser` (dim) at the end.

### 13. Attachments

```
3 attachments · images open in Quick Look                                     (dim)
▣ checkout-error.png        248 KB  PNG image     Bob K · 2d ago            enter preview   (cursor row: selection bg)
▣ mobile-preorder.png       412 KB  PNG image     Bob K · 1h ago            enter preview
▤ search-api-v2.pdf         1.2 MB  PDF           Carol N · 3d ago          enter preview
```
- Columns: icon blue, name (flex, truncated), size dim right-aligned (≈ 9 cols), type dim (≈ 12), `author · ago` dim (≈ 19), action blue right-aligned (≈ 22).
- Mode text in the first line: `inline (Kitty graphics)` · `in Quick Look` (macOS; `in the default viewer` on Linux and Windows, see 22) · `in the browser`.
- Image action: `enter full size` (inline) · `enter preview` (Quick Look) · `enter open in browser` (browser). Non-images: `enter preview`, or `enter open in browser` in browser mode.
- Opening a non-image: toast `▤ search-api-v2.pdf opened in Quick Look` (blue; `opened in the default viewer` on Linux and Windows), or `↗ search-api-v2.pdf opened in the browser` (blue) in browser mode.

### 14. Image viewer (inline mode, `enter` on an image)

```
checkout-error.png  1280×720 · 248 KB · image 1 of 2 · SHOP-1182                          inline · Kitty graphics
─────────────────────────────────────────────────────────────────────────────────────────────────────────────
                         (image centred, as large as the pane allows at its aspect ratio)
```
Name bold, meta dim, right label dim. Images are deleted from the terminal on leave.
Hints: `esc back · ←→ image · p Quick Look · o browser` (`p default viewer` on Linux and Windows; the help overlay says the same)

### 15. From link

Description screen (11) plus a first line above the header:
`↩ opened from a link in pane 1 claude · ` (dim) + `esc back to list` (blue).

## Status change (`t`)

### 16. Transition picker

Overlay title `Change status · SHOP-1182`.
```
now ● In Progress                                     (now dim, status in its category colour)
▸ Back to To Do        →  ● To Do                     (cursor row: selection bg, ▸ blue)
  Block                →  ● Blocked
  Send to review       →  ● In Review
  Ready for QA         →  ● QA
  Done                 →  ● Done        asks for Resolution          (note yellow)
  Cancel               →  ● Cancelled   needs fields in Jira ↗       (note dim)
─────
↑↓ move   enter apply   esc cancel                    (blue)
```
- Name ≈ 19 cols, `→` dim, `● target` in the target's category colour.
- Notes: `asks for <field>` (yellow) when the transition needs fields the form can fill, `needs fields in Jira ↗` (dim) when it needs fields only Jira can edit.
- Applying a transition without fields closes the overlay; toast (green) `✓ SHOP-1182 → In Review`, plus ` · hidden by the status filter` when the row leaves the list.
- Hints: `↑↓ move · enter apply · esc cancel`

### 17. Fields form

Overlay title `Done · SHOP-1182` (`<transition> · <key>`).
```
● In Progress → ● Done                                (from/to in category colours, arrow dim)

Resolution *                                          (* red)
( ) Done                                              (cursor row: selection bg)
( ) Won't Do
( ) Duplicate
( ) Cannot Reproduce
Pick a resolution                                     (red, only after ctrl+s without a choice)

Comment optional · posted with the status change      (hint dim)
┌──────────────────────────────────────────────┐
│ Merged in !57, deployed to staging.          │      (3 rows, mantle bg, border colour, placeholder dim)
└──────────────────────────────────────────────┘
─────
ctrl+s apply   esc back   tab field · ↑↓ option · space choose   (actions blue, last part dim)
```
- Chosen radio: `(•)` green; unchosen `( )` dim.
- Validation text: `Pick a <field name, lower case>`.
- Success: toast (green) `✓ SHOP-1182 → Done · resolution Done` (+ ` · hidden by the status filter`).
- `esc` goes back to the transition picker.
- `↑` `↓` move the cursor between options; `space` or `enter` chooses the option under the cursor. Nothing is chosen
  when the form opens.
- Hints: `tab field · ↑↓ option · space choose · ctrl+s apply · esc back`

### 18. Needs browser

Transition picker (16) with the cursor on `Cancel` and a box under the rows (error banner bg):
```
Cancel needs fields only Jira can edit: Cancellation reason (cascading select).   (red)
enter opens SHOP-1182 in the browser                                               (blue)
```
Fields are listed as `<name> (<kind>)`, joined with `, `. `enter` opens the ticket, closes the overlay and shows the toast `↗ SHOP-1182 opened in the browser` (blue).

## Setup

Both screens: header status red, search and summary lines hidden (divider stays), centred box ≈ 85 cols, red border, padding 2 cols:
```
<title>                                                                   (bold)
<text>                                                                    (subtext)
<ask>                                                                     (subtext)
<command>                                                                 (peach)
Create a classic token at id.atlassian.com/manage-profile/security/api-tokens   (dim)
("Create API token", not "Create API token with scopes")                  (dim)
```
The command is the plugin's `login` subcommand: `<binary> --email <email> login`. The real screens show the running
binary's full path (double-quoted when it contains a space) and the resolved email; docs and goldens show
`<plugin dir>/bin/herdr-jira` and `<your Atlassian email>`.
Hints: `r retry · q close`

### 19. Token missing

Header status `✗ no token`.
- title `Jira token not found`
- text `herdr-jira reads your Atlassian API token from the system keyring (service jira-herdr, account = your Atlassian email).`
- ask `Store it from any shell pane, then press r here:`
- command `<plugin dir>/bin/herdr-jira --email <your Atlassian email> login`

### 20. Token rejected

Header status `✗ token rejected`.
- title `Can't reach Jira`
- text `Token rejected for acme.atlassian.net (401 Unauthorized).`
- ask `Create a new token, store it again, then press r here:`
- command `<plugin dir>/bin/herdr-jira --email <your Atlassian email> login` (`login` replaces the stored token)

## Image modes

The mode changes the image cards, the attachments texts and what `enter` on an image does. Toasts are blue unless noted.

### 21. Inline (Kitty graphics)

Images drawn in place (Description, Comments); captions end with `enter full size`; Attachments says `images open inline (Kitty graphics)`. `enter` on an image opens the Image viewer (14), no toast.

### 22. Quick Look

Cards end with `enter preview`; Attachments says `images open in Quick Look`. `enter` → toast `▣ checkout-error.png opened in Quick Look · space or esc there closes it`.

Quick Look exists only on macOS. On Linux (`xdg-open`) and Windows (the file's default app) the texts name the default viewer instead: Attachments says `images open in the default viewer`, `enter` → toast `▣ checkout-error.png opened in the default viewer` (no closing hint), the viewer hint and help say `p default viewer`.

### 23. Browser

Cards end with `enter open in browser`; Attachments says `images open in the browser`. `enter` → toast `↗ checkout-error.png opened in the browser`.

### 24. Quick Look failed

Quick Look mode; opening failed, the image went to the browser instead. Toast (red): `✗ Quick Look failed for checkout-error.png · opened in the browser`; on Linux and Windows `✗ Default viewer failed for checkout-error.png · opened in the browser`.

## Added after review (not drawn on the design page, same style)

- Detail error: the detail header comes from the list row (tabs without counts); the body is the banner `✗ Couldn't load SHOP-1182: Jira did not answer within 15s (acme.atlassian.net).` (red on error banner bg) + right `r retry` (text colour). The list is not affected.
- First-load error (timeout, network): the setup box layout with title `Can't reach Jira`, text `Jira did not answer within 15s (acme.atlassian.net).`, ask `Press r to retry.`, no command and no token lines. Header status `✗ can't reach Jira` (red).
- Rate limited: header status `Jira rate limit · retrying in 8s` (yellow) while the automatic retry waits. Still limited after it: refresh → the Refresh failed banner with `✗ Refresh failed: Jira rate limit (429 Too Many Requests). Showing the list from 1 min ago.`; first load → the first-load error box with text `Jira rate limit (429 Too Many Requests) on acme.atlassian.net.`
- Site not configured: setup box, header status `✗ not configured`; title `Jira site not configured`; text `herdr-jira takes the site and email from acli jira auth status, or from its config file:`; the config path (peach, the resolved path on the real screen, `<plugin config dir>/config.toml` in docs and goldens); the two keys (peach) `site = "acme.atlassian.net"` and `email = "<your Atlassian email>"`; ask `Log in with acli jira auth login or create the file, then press r here:`; no token lines.
- Already running: centred like the empty state: `herdr-jira is already running` (bold) / `Another herdr-jira pane is open in this workspace.` (dim) / `any key closes this pane` (blue). Hints: `any key close`.
- People search without permission: Assignee picker with `search dan█`; Me and Unassigned stay pinned; under `PEOPLE · type to search all users` one dim line `No people found · searching people needs the Browse users permission`.
- External image link (ADF `media` of type `external`): a card like the image card: selection bg, `↗` blue, the URL (text colour, truncated), ` · `, `enter open in browser` (blue). Focusable with `tab` like images; never downloaded or drawn inline.
- Foreign-site link: toast line (yellow) `Ticket is on another Jira site (<host>)`.
- Unrecognised link (not `https://<site>/browse/KEY`): toast line (red) `✗ Ticket link not recognised: <url>`.
- From link without a known source pane: breadcrumb `↩ opened from a link · ` (dim) + `esc back to list` (blue). The ticket header shows the status only once it is known (a link to a ticket outside the list shows only the key until the ticket loads).
- Setup failed (any other setup error, for example a keyring that can't be read or a malformed `config.toml`): the
  setup box layout with header status `✗ setup failed` (red), title `Can't start herdr-jira`, the error text, ask
  `Press r to retry.`; no command and no token lines. Hints: `r retry · q close`.
- Startup warning (herdr theme unreadable, link hand-off failed, no state directory): toast line (red) `✗ <warning>`
  (several joined with `; `) above the hints until the first key press.
- Token rejected on a refresh (401 after the list loaded): the Token rejected screen (20), not the Refresh failed
  banner.
- Active attachment off macOS (anything but images, PDFs and plain text, e.g. `invoice.hta`): opens in the browser
  in every mode; the card and the Attachments row say `enter open in browser`, the toast `↗ invoice.hta opened in the
  browser`.
- Help (`?`): overlay titled `Keys`, one line per key (`key` blue, description text colour), grouped `List`, `Search`, `Filters form and pickers` (column 1), `Detail`, `Viewer`, `Sort`, `Status change` (column 2); `esc close` (blue) at the bottom. Hints: `esc close`.
