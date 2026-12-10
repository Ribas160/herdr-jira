# Jira client fixtures

Two kinds of fixtures live here. Both use the same neutral vocabulary: site `acme.atlassian.net`,
projects `SHOP`, `BILL`, `PAY`, `OPS`, `DOCS`, invented people with `712020:0f3c6a1e-…` account ids
and `@example.com` emails.

- **Hand-written** (`myself.json`, `search_page.json`, `statuses.json`, `transitions.json`, …): edge cases a
  real site may not show, such as mixed status categories, unknown categories, two project pages, null
  priorities and transition screens with fields. The recorded site has no transition screens, so
  `transitions.json` stays hand-built from the documented `expand=transitions.fields` shape.
- **Recorded** (`recorded_*.json`): real REST v3 responses, scrubbed. `recorded_test.go` runs every client
  call against them.

| File | Request |
|---|---|
| `recorded_myself.json` | `GET /myself` |
| `recorded_search.json` | `POST /search/jql` `{"jql":"updated >= -30d ORDER BY updated DESC","maxResults":5,"fields":[summary,status,assignee,reporter,priority,issuetype,project,updated,attachment,comment]}` |
| `recorded_count.json` | `POST /search/approximate-count` `{"jql":"updated >= -30d"}` |
| `recorded_projects.json` | `GET /project/search?startAt=0&maxResults=100` (trimmed to the projects the other recordings use) |
| `recorded_statuses.json` | `GET /status` |
| `recorded_users.json` | `GET /user/search?query=a&maxResults=20` |
| `recorded_fields.json` | `GET /field` (system fields plus the stock Jira Software custom fields; other custom fields dropped) |
| `recorded_issue_media.json` | `GET /issue/{id}?fields=<detail fields>,<sprint field>&expand=renderedFields`: image in `mediaSingle`, file in `mediaGroup`, code block, inline card |
| `recorded_issue_inline.json` | same request: file in `mediaInline`, image in `mediaSingle`, ordered list |
| `recorded_issue_rich.json` | same request: headings, lists, table, task list, parent |
| `recorded_comments.json` | `GET /issue/{id}/comment?orderBy=-created&maxResults=100&expand=renderedBody` |
| `recorded_transitions.json` | `GET /issue/{id}/transitions?expand=transitions.fields` |

No recorded ticket had an image, a table, a code block and a task list at once, so these are spread over
the three issue recordings. Tickets with files are found with `attachments is not EMPTY`
(`attachment is not EMPTY` silently matches nothing).

## Recording

Read-only requests only: `GET`, plus `POST /search/jql` and `POST /search/approximate-count`. Site, email
and token come from the machine, never from this repo, and the token never appears on a command line:

```sh
SITE=$(acli jira auth status | awk '/Site:/{print $2}')
EMAIL=$(acli jira auth status | awk '/Email:/{print $2}')
RAW=$(mktemp -d)   # outside the repo, deleted after scrubbing

jira_get() {  # jira_get <path?query> <out file>
  printf 'user = "%s:%s"\n' "$EMAIL" "$(security find-generic-password -s jira-herdr -a "$EMAIL" -w)" |
    curl -s -K - -H 'Accept: application/json' -o "$RAW/$2" "https://$SITE/rest/api/3$1"
}

jira_post() {  # jira_post <path> <json body> <out file>, read-only search endpoints only
  printf 'user = "%s:%s"\n' "$EMAIL" "$(security find-generic-password -s jira-herdr -a "$EMAIL" -w)" |
    curl -s -K - -H 'Accept: application/json' -H 'Content-Type: application/json' \
      --data-binary "$2" -o "$RAW/$3" "https://$SITE/rest/api/3$1"
}
```

These helpers read a token stored with `security add-generic-password`. A token stored by `herdr-jira login` on
macOS reads back as `go-keyring-base64:<base64>`: strip the prefix and base64-decode it first.

Take the sprint field id from `GET /field` (`schema.custom == "com.pyxis.greenhopper.jira:gh-sprint"`)
and pick the tickets by scanning `POST /search/jql` pages (`fields: ["description"]`) for the ADF node
types you need.

## Scrubbing

Transform the raw responses with a script (stdlib only, run with `python3 -I`) that rebuilds every
document and replaces each value class below. Anything the script does not recognise is replaced and
reported, never passed through.

| Value | Replacement |
|---|---|
| site host in any URL (`self`, `content`, `thumbnail`, `iconUrl`, `nextPage`, links) | `acme.atlassian.net` |
| other hosts (links, inline cards, avatars, gravatar hashes) | `https://example.com/…` |
| account ids, display names, emails | one invented person per account, the same everywhere (mentions, rendered `data-account-id`) |
| `timeZone`, `locale` | `UTC`, `en_US` |
| timestamps | same instant in UTC (`+0000`); rendered dates recomputed from them |
| project keys and names, issue keys | `SHOP`, `BILL`, `PAY`, `OPS`, `DOCS` …, issue numbers kept |
| status, issue type, priority, transition names | stock names kept, workflow-specific ones invented |
| summaries, labels, sprint names and goals, status and type descriptions | invented |
| ADF text | neutral English of similar length; `code` marks → identifiers; code blocks → neutral code, line count kept |
| ADF attrs | `mention.id`/`text` → the invented person; `link.href`, `inlineCard.url` → neutral URLs; `media.id`, `localId` → fake UUIDs; `collection` → `""`; `alt` → the invented filename; emoji → `:thumbsup:` |
| attachment filenames | `screenshot-N.png`, `notes-N.txt` …, extension kept |
| rendered HTML | parsed and rebuilt: texts neutral, `alt`/`title`/`data-attachment-name` invented, `data-media-services-id` → the same fake UUID as the ADF, attachment ids kept |

Node types, marks, list nesting and attachment ids stay as recorded, so the media mapping keeps working:
`media.alt` equals an attachment `filename`, and `data-media-services-id` in the rendered HTML equals the
`id` of the `media`/`mediaInline` node and points at the attachment's `/attachment/content/<id>`
(`TestRecordedMediaMapping`).

## Checks before committing

Build a deny-list outside the repo from the raw responses: the site host, internal hosts found in
links, emails, display names, account ids, project keys (`KEY-<digit>`) and names. Skip terms that
would match ordinary words. Then expect no output from:

```sh
git grep -n -i -E '<the repo hygiene patterns>'
grep -n -i -F -f "$DENYLIST" internal/jira/testdata/*.json
grep -o -h -E 'https?://[^/"\\ ]+' internal/jira/testdata/*.json | sort -u   # only acme.atlassian.net and example.com
```

Delete `$RAW` afterwards; raw responses and the deny-list never enter the repo.
