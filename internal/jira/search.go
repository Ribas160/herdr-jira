package jira

import (
	"context"
	"net/http"
)

const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

var listFields = []string{"summary", "status", "assignee", "reporter", "priority", "issuetype", "project", "updated", "created", "duedate", "attachment", "comment"}

type searchRequest struct {
	JQL           string   `json:"jql"`
	MaxResults    int      `json:"maxResults"`
	NextPageToken string   `json:"nextPageToken,omitempty"`
	Fields        []string `json:"fields"`
}

type searchResponse struct {
	Issues        []issueJSON `json:"issues"`
	NextPageToken string      `json:"nextPageToken"`
	IsLast        bool        `json:"isLast"`
}

type issueJSON struct {
	Key    string         `json:"key"`
	Fields listFieldsJSON `json:"fields"`
}

type listFieldsJSON struct {
	issueFieldsJSON
	Attachment []struct{} `json:"attachment"`
	Comment    struct {
		Total int `json:"total"`
	} `json:"comment"`
}

type countRequest struct {
	JQL string `json:"jql"`
}

type countResponse struct {
	Count int `json:"count"`
}

func (c *Client) Search(ctx context.Context, jql, pageToken string, limit int) (Page, error) {
	request := searchRequest{JQL: jql, MaxResults: pageSize(limit), NextPageToken: pageToken, Fields: listFields}

	var decoded searchResponse

	if err := c.do(ctx, http.MethodPost, "/search/jql", nil, request, &decoded); err != nil {
		return Page{}, err
	}

	return decoded.page(), nil
}

func (c *Client) Count(ctx context.Context, where string) (int, error) {
	var decoded countResponse

	if err := c.do(ctx, http.MethodPost, "/search/approximate-count", nil, countRequest{JQL: where}, &decoded); err != nil {
		return 0, err
	}

	return decoded.Count, nil
}

func pageSize(limit int) int {
	if limit <= 0 {
		return DefaultPageSize
	}

	return min(limit, MaxPageSize)
}

func (r searchResponse) page() Page {
	page := Page{Issues: make([]Issue, 0, len(r.Issues))}

	for _, issue := range r.Issues {
		page.Issues = append(page.Issues, issue.issue())
	}

	if !r.IsLast {
		page.NextPageToken = r.NextPageToken
	}

	return page
}

func (i issueJSON) issue() Issue {
	issue := i.Fields.issue(i.Key)
	issue.CommentCount = i.Fields.Comment.Total
	issue.AttachmentCount = len(i.Fields.Attachment)

	return issue
}
