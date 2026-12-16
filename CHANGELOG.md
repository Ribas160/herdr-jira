# Changelog

The version lives in `herdr-plugin.toml` (`herdr plugin list` shows it). Releases are tagged `vX.Y.Z`.

## 0.3.0

- `s` opens a sort menu: updated, created, priority, status, due date, project or key; `enter` on the current sort
  reverses it. Sorting runs in Jira (`ORDER BY`), so every page follows it, and the list's date column and the
  preview show the sorted date (created age, days until due).
- The `a`, `p` and `s` filter shortcuts are gone: filters are edited in the `f` form.

## 0.2.0

- `f` opens a filters form: assignee, project, status and search in one place, applied together.
- Searching a project key (`ms`, `MS-`) finds every ticket of that project as well as the text matches.

## 0.1.1

- The plugin tab is named `Jira`, and toggle or a link click switches to it, also for a tab that is already open.

## 0.1.0

- First release: browse, filter, search and read Jira Cloud tickets in a herdr tab, view images inline or in a
  previewer, and change a ticket's status.
