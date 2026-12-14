package main

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

const currentUser = "currentUser()"

// The fake understands only the JQL that internal/filter generates: clauses joined by AND, each an
// atom or a parenthesised OR of atoms.
func matches(jql string, issue jira.Detail, me string) bool {
	where, _, _ := strings.Cut(jql, " ORDER BY ")

	for _, clause := range splitTop(where, " AND ") {
		if !matchesClause(clause, issue, me) {
			return false
		}
	}

	return true
}

func matchesClause(clause string, issue jira.Detail, me string) bool {
	if strings.HasPrefix(clause, "(") {
		clause = clause[1 : len(clause)-1]
	}

	for _, atom := range splitTop(clause, " OR ") {
		if matchesAtom(atom, issue, me) {
			return true
		}
	}

	return false
}

func matchesAtom(atom string, issue jira.Detail, me string) bool {
	field, rest, _ := strings.Cut(atom, " ")

	switch {
	case atom == "statusCategory != Done":
		return issue.Status.Category != jira.CategoryDone
	case atom == "assignee is EMPTY":
		return issue.Assignee == nil
	case field == "assignee":
		return issue.Assignee != nil && slices.Contains(assignees(rest, me), issue.Assignee.AccountID)
	case field == "project":
		return slices.Contains(listValues(rest), issue.Project.Key)
	case field == "status":
		return slices.Contains(listValues(rest), issue.Status.Name)
	case field == "key":
		return strings.EqualFold(strings.TrimPrefix(rest, "= "), issue.Key)
	case field == "summary":
		return containsFold(issue.Summary, searchText(rest))
	case field == "description":
		return containsFold(plainText(issue.Description), searchText(rest))
	}

	return field == "created"
}

func assignees(list, me string) []string {
	values := listValues(list)

	for i, value := range values {
		if value == currentUser {
			values[i] = me
		}
	}

	return values
}

func listValues(list string) []string {
	if value, ok := strings.CutPrefix(list, "= "); ok {
		return []string{unquote(value)}
	}

	inner := strings.TrimSuffix(strings.TrimPrefix(list, "in ("), ")")
	var values []string

	for _, value := range splitTop(inner, ", ") {
		values = append(values, unquote(value))
	}

	return values
}

func searchText(operand string) string {
	term := unquote(strings.TrimPrefix(operand, "~ "))

	return strings.TrimSuffix(strings.ReplaceAll(term, `\`, ""), "*")
}

func unquote(value string) string {
	if !strings.HasPrefix(value, `"`) {
		return value
	}

	var b strings.Builder
	inner := value[1 : len(value)-1]

	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' && i+1 < len(inner) {
			i++
		}

		b.WriteByte(inner[i])
	}

	return b.String()
}

func splitTop(s, sep string) []string {
	var parts []string
	depth, quoted, start := 0, false, 0

	for i := 0; i < len(s); i++ {
		switch {
		case quoted && s[i] == '\\':
			i++
		case s[i] == '"':
			quoted = !quoted
		case !quoted && s[i] == '(':
			depth++
		case !quoted && s[i] == ')':
			depth--
		case !quoted && depth == 0 && strings.HasPrefix(s[i:], sep):
			parts = append(parts, s[start:i])
			start = i + len(sep)
			i = start - 1
		}
	}

	return append(parts, s[start:])
}

func containsFold(text, term string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(term))
}

func plainText(doc json.RawMessage) string {
	var node any

	if err := json.Unmarshal(doc, &node); err != nil {
		return ""
	}

	return strings.Join(texts(node), " ")
}

func texts(node any) []string {
	var found []string

	switch value := node.(type) {
	case map[string]any:
		if text, ok := value["text"].(string); ok {
			found = append(found, text)
		}

		found = append(found, texts(value["content"])...)
	case []any:
		for _, child := range value {
			found = append(found, texts(child)...)
		}
	}

	return found
}
