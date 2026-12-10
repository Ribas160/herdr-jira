package jira

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

const (
	projectPageSize   = 100
	userSearchLimit   = 20
	activeSprintState = "active"
	atlassianAccount  = "atlassian"
	sprintFieldSchema = "com.pyxis.greenhopper.jira:gh-sprint"
)

var categoryTieOrder = []Category{CategoryDone, CategoryProgress, CategoryTodo}

type projectPage struct {
	Values []Project `json:"values"`
	IsLast bool      `json:"isLast"`
}

type userJSON struct {
	User
	Active      bool   `json:"active"`
	AccountType string `json:"accountType"`
}

type fieldJSON struct {
	ID     string `json:"id"`
	Schema struct {
		Custom string `json:"custom"`
	} `json:"schema"`
}

type sprintJSON struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

type statusTally struct {
	name   string
	counts [categoryCount]int
}

func (c *Client) Myself(ctx context.Context) (User, error) {
	var user User

	if err := c.do(ctx, http.MethodGet, "/myself", nil, nil, &user); err != nil {
		return User{}, err
	}

	return user, nil
}

func (c *Client) Projects(ctx context.Context) ([]Project, error) {
	var projects []Project

	for {
		page, err := c.projectPage(ctx, len(projects))

		if err != nil {
			return nil, err
		}

		projects = append(projects, page.Values...)

		if page.IsLast || len(page.Values) == 0 {
			return projects, nil
		}
	}
}

func (c *Client) projectPage(ctx context.Context, startAt int) (projectPage, error) {
	query := url.Values{"startAt": {strconv.Itoa(startAt)}, "maxResults": {strconv.Itoa(projectPageSize)}}

	var page projectPage

	if err := c.do(ctx, http.MethodGet, "/project/search", query, nil, &page); err != nil {
		return projectPage{}, err
	}

	return page, nil
}

func (c *Client) Statuses(ctx context.Context) ([]Status, error) {
	var statuses []statusJSON

	if err := c.do(ctx, http.MethodGet, "/status", nil, nil, &statuses); err != nil {
		return nil, err
	}

	return groupStatuses(statuses), nil
}

func (c *Client) SearchUsers(ctx context.Context, text string) ([]User, error) {
	query := url.Values{"query": {text}, "maxResults": {strconv.Itoa(userSearchLimit)}}

	var found []userJSON

	if err := c.do(ctx, http.MethodGet, "/user/search", query, nil, &found); err != nil {
		return nil, err
	}

	return activePeople(found), nil
}

func (c *Client) SprintField(ctx context.Context) (string, error) {
	var fields []fieldJSON

	if err := c.do(ctx, http.MethodGet, "/field", nil, nil, &fields); err != nil {
		return "", err
	}

	for _, field := range fields {
		if field.Schema.Custom == sprintFieldSchema {
			return field.ID, nil
		}
	}

	return "", nil
}

func groupStatuses(statuses []statusJSON) []Status {
	var tallies []statusTally
	positions := map[string]int{}

	for _, status := range statuses {
		position, seen := positions[status.Name]

		if !seen {
			position = len(tallies)
			positions[status.Name] = position
			tallies = append(tallies, statusTally{name: status.Name})
		}

		tallies[position].counts[CategoryOf(status.StatusCategory.Key)]++
	}

	grouped := make([]Status, 0, len(tallies))

	for _, tally := range tallies {
		grouped = append(grouped, Status{Name: tally.name, Category: dominantCategory(tally.counts)})
	}

	return grouped
}

func dominantCategory(counts [categoryCount]int) Category {
	best := categoryTieOrder[0]

	for _, category := range categoryTieOrder {
		if counts[category] > counts[best] {
			best = category
		}
	}

	return best
}

func activePeople(found []userJSON) []User {
	people := make([]User, 0, len(found))

	for _, user := range found {
		if user.Active && user.AccountType == atlassianAccount {
			people = append(people, user.User)
		}
	}

	return people
}

func sprintName(raw json.RawMessage) string {
	var sprints []sprintJSON

	if err := json.Unmarshal(raw, &sprints); err != nil || len(sprints) == 0 {
		return ""
	}

	for _, sprint := range sprints {
		if sprint.State == activeSprintState {
			return sprint.Name
		}
	}

	return sprints[len(sprints)-1].Name
}
