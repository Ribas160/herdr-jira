package ui

import (
	"context"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

const keepSearchRows = jira.MaxPageSize

type refreshTarget struct {
	rows int
	keep string
}

func searchWindow(ctx context.Context, client Jira, jql string, target refreshTarget) (jira.Page, error) {
	var window jira.Page

	for {
		page, err := client.Search(ctx, jql, window.NextPageToken, refreshPageSize(target.rows-len(window.Issues)))

		if err != nil {
			return jira.Page{}, err
		}

		before := len(window.Issues)
		window.Issues = appendNewIssues(window.Issues, page.Issues)
		window.NextPageToken = page.NextPageToken

		if len(window.Issues) == before || !target.wantsMore(window) {
			return window, nil
		}
	}
}

func (t refreshTarget) wantsMore(window jira.Page) bool {
	if window.NextPageToken == "" {
		return false
	}

	rows := len(window.Issues)

	if rows < t.rows {
		return true
	}

	return t.keep != "" && indexOfKey(window.Issues, t.keep) < 0 && rows < t.rows+keepSearchRows
}

func refreshPageSize(missing int) int {
	return min(max(missing, jira.DefaultPageSize), jira.MaxPageSize)
}

func appendNewIssues(issues, page []jira.Issue) []jira.Issue {
	for _, issue := range page {
		if indexOfKey(issues, issue.Key) < 0 {
			issues = append(issues, issue)
		}
	}

	return issues
}
