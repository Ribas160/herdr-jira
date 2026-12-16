package jira

import (
	"strings"
	"time"
)

type Category int

const (
	CategoryTodo Category = iota
	CategoryProgress
	CategoryDone
)

const categoryCount = CategoryDone + 1

type PriorityLevel int

const (
	PriorityUnknown PriorityLevel = iota
	PriorityLowest
	PriorityLow
	PriorityMedium
	PriorityHigh
	PriorityHighest
)

const jiraTimeLayout = "2006-01-02T15:04:05.000-0700"

var categoryKeys = map[string]Category{
	"new":           CategoryTodo,
	"indeterminate": CategoryProgress,
	"done":          CategoryDone,
}

var priorityNames = map[string]PriorityLevel{
	"highest": PriorityHighest,
	"high":    PriorityHigh,
	"medium":  PriorityMedium,
	"low":     PriorityLow,
	"lowest":  PriorityLowest,
}

type User struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

type Status struct {
	Name     string
	Category Category
}

type Priority struct {
	Name  string
	Level PriorityLevel
}

type IssueType struct {
	Name string `json:"name"`
}

type Project struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type Issue struct {
	Key             string
	Summary         string
	Status          Status
	Priority        *Priority
	Type            IssueType
	Project         Project
	Assignee        *User
	Reporter        *User
	Updated         time.Time
	Created         time.Time
	Due             time.Time
	CommentCount    int
	AttachmentCount int
}

type Page struct {
	Issues        []Issue
	NextPageToken string
}

type statusJSON struct {
	Name           string `json:"name"`
	StatusCategory struct {
		Key string `json:"key"`
	} `json:"statusCategory"`
}

type priorityJSON struct {
	Name string `json:"name"`
}

type issueFieldsJSON struct {
	Summary   string        `json:"summary"`
	Status    statusJSON    `json:"status"`
	Priority  *priorityJSON `json:"priority"`
	IssueType IssueType     `json:"issuetype"`
	Project   Project       `json:"project"`
	Assignee  *User         `json:"assignee"`
	Reporter  *User         `json:"reporter"`
	Updated   string        `json:"updated"`
	Created   string        `json:"created"`
	DueDate   string        `json:"duedate"`
}

func (f issueFieldsJSON) issue(key string) Issue {
	return Issue{
		Key:      key,
		Summary:  f.Summary,
		Status:   f.Status.status(),
		Priority: f.Priority.priority(),
		Type:     f.IssueType,
		Project:  f.Project,
		Assignee: f.Assignee,
		Reporter: f.Reporter,
		Updated:  parseTime(f.Updated),
		Created:  parseTime(f.Created),
		Due:      parseDate(f.DueDate),
	}
}

func CategoryOf(key string) Category {
	category, ok := categoryKeys[key]

	if !ok {
		return CategoryTodo
	}

	return category
}

func PriorityLevelOf(name string) PriorityLevel {
	return priorityNames[strings.ToLower(strings.TrimSpace(name))]
}

func (s statusJSON) status() Status {
	return Status{Name: s.Name, Category: CategoryOf(s.StatusCategory.Key)}
}

func (p *priorityJSON) priority() *Priority {
	if p == nil {
		return nil
	}

	return &Priority{Name: p.Name, Level: PriorityLevelOf(p.Name)}
}

// A due date has no time or zone: it is the calendar day in the viewer's own time zone.
func parseDate(value string) time.Time {
	parsed, err := time.ParseInLocation(time.DateOnly, value, time.Local)

	if err != nil {
		return time.Time{}
	}

	return parsed
}

func parseTime(value string) time.Time {
	for _, layout := range []string{jiraTimeLayout, time.RFC3339} {
		parsed, err := time.Parse(layout, value)

		if err == nil {
			return parsed
		}
	}

	return time.Time{}
}
