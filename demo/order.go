package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

// The fake orders by the first ORDER BY field that internal/filter generates, newest updated after that.
func sortIssues(issues []jira.Issue, jql string) {
	_, order, _ := strings.Cut(jql, " ORDER BY ")
	first, _, _ := strings.Cut(order, ",")
	field, dir, _ := strings.Cut(strings.TrimSpace(first), " ")
	desc := dir == "DESC"

	slices.SortStableFunc(issues, func(a, b jira.Issue) int {
		if c := compareField(field, desc, a, b); c != 0 {
			return c
		}

		return b.Updated.Compare(a.Updated)
	})
}

func compareField(field string, desc bool, a, b jira.Issue) int {
	if field == "duedate" {
		return compareDue(a.Due, b.Due, desc)
	}

	c := ascending(field, a, b)

	if desc {
		return -c
	}

	return c
}

func ascending(field string, a, b jira.Issue) int {
	switch field {
	case "created":
		return a.Created.Compare(b.Created)
	case "priority":
		return cmp.Compare(priorityLevel(a), priorityLevel(b))
	case "status":
		return cmp.Compare(statusOrder(a.Status.Name), statusOrder(b.Status.Name))
	case "project":
		return cmp.Compare(a.Project.Key, b.Project.Key)
	case "key":
		return cmp.Or(cmp.Compare(a.Project.Key, b.Project.Key), cmp.Compare(keyNumber(a.Key), keyNumber(b.Key)))
	}

	return a.Updated.Compare(b.Updated)
}

// Like Jira, an empty due date sorts last ascending and first descending.
func compareDue(a, b time.Time, desc bool) int {
	switch {
	case a.IsZero() && b.IsZero():
		return 0
	case a.IsZero():
		return boolOrder(!desc)
	case b.IsZero():
		return boolOrder(desc)
	case desc:
		return b.Compare(a)
	}

	return a.Compare(b)
}

func boolOrder(after bool) int {
	if after {
		return 1
	}

	return -1
}

func priorityLevel(issue jira.Issue) jira.PriorityLevel {
	if issue.Priority == nil {
		return jira.PriorityUnknown
	}

	return issue.Priority.Level
}

func statusOrder(name string) int {
	return slices.IndexFunc(statuses, func(s jira.Status) bool { return s.Name == name })
}

func keyNumber(key string) int {
	_, number, _ := strings.Cut(key, "-")
	n, _ := strconv.Atoi(number)

	return n
}
