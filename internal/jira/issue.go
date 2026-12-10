package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const commentPageSize = 100

var detailFields = []string{"summary", "status", "issuetype", "priority", "assignee", "reporter", "labels", "created", "updated", "description", "attachment", "parent", "project"}

var (
	htmlTagPattern      = regexp.MustCompile(`<[A-Za-z][^>]*>`)
	mediaServicesIDAttr = regexp.MustCompile(`\bdata-media-services-id\s*=\s*["']([^"']+)["']`)
	attachmentContentID = regexp.MustCompile(regexp.QuoteMeta(apiPath+attachmentContentPath) + `(\d+)`)
)

type Parent struct {
	Key     string
	Summary string
}

type Attachment struct {
	ID       string
	Filename string
	MimeType string
	Size     int64
	Author   *User
	Created  time.Time
}

type Detail struct {
	Issue
	Labels      []string
	Created     time.Time
	Sprint      string
	Parent      *Parent
	Description json.RawMessage
	Attachments []Attachment
	MediaIDs    map[string]string
}

type Comment struct {
	ID       string
	Author   *User
	Body     json.RawMessage
	Created  time.Time
	Updated  time.Time
	MediaIDs map[string]string
}

type Comments struct {
	Total int
	Items []Comment
}

type detailJSON struct {
	Key            string          `json:"key"`
	Fields         json.RawMessage `json:"fields"`
	RenderedFields struct {
		Description string `json:"description"`
	} `json:"renderedFields"`
}

type detailFieldsJSON struct {
	issueFieldsJSON
	Labels      []string         `json:"labels"`
	Created     string           `json:"created"`
	Description json.RawMessage  `json:"description"`
	Attachment  []attachmentJSON `json:"attachment"`
	Parent      *parentJSON      `json:"parent"`
}

type parentJSON struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
	} `json:"fields"`
}

type attachmentJSON struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
	Author   *User  `json:"author"`
	Created  string `json:"created"`
}

type commentsJSON struct {
	Total    int           `json:"total"`
	Comments []commentJSON `json:"comments"`
}

type commentJSON struct {
	ID           string          `json:"id"`
	Author       *User           `json:"author"`
	Body         json.RawMessage `json:"body"`
	RenderedBody string          `json:"renderedBody"`
	Created      string          `json:"created"`
	Updated      string          `json:"updated"`
}

func (c *Client) Issue(ctx context.Context, key, sprintField string) (Detail, error) {
	query := url.Values{"fields": {issueFields(sprintField)}, "expand": {"renderedFields"}}

	var decoded detailJSON

	if err := c.do(ctx, http.MethodGet, issuePath(key), query, nil, &decoded); err != nil {
		return Detail{}, err
	}

	return decoded.detail(sprintField)
}

func (c *Client) Comments(ctx context.Context, key string) (Comments, error) {
	query := url.Values{"orderBy": {"-created"}, "maxResults": {strconv.Itoa(commentPageSize)}, "expand": {"renderedBody"}}

	var decoded commentsJSON

	if err := c.do(ctx, http.MethodGet, issuePath(key)+"/comment", query, nil, &decoded); err != nil {
		return Comments{}, err
	}

	return decoded.comments(), nil
}

func issuePath(key string) string {
	return "/issue/" + url.PathEscape(key)
}

func issueFields(sprintField string) string {
	fields := slices.Clone(detailFields)

	if sprintField != "" {
		fields = append(fields, sprintField)
	}

	return strings.Join(fields, ",")
}

func (d detailJSON) detail(sprintField string) (Detail, error) {
	var fields detailFieldsJSON

	if err := d.decodeFields(&fields); err != nil {
		return Detail{}, err
	}

	sprint, err := d.sprint(sprintField)

	if err != nil {
		return Detail{}, err
	}

	return Detail{
		Issue:       fields.issue(d.Key),
		Labels:      fields.Labels,
		Created:     parseTime(fields.Created),
		Sprint:      sprint,
		Parent:      fields.Parent.parent(),
		Description: document(fields.Description),
		Attachments: attachments(fields.Attachment),
		MediaIDs:    MediaIDs(d.RenderedFields.Description),
	}, nil
}

func (d detailJSON) decodeFields(out any) error {
	if len(d.Fields) == 0 {
		return nil
	}

	if err := json.Unmarshal(d.Fields, out); err != nil {
		return decodeError(err.Error())
	}

	return nil
}

func (d detailJSON) sprint(sprintField string) (string, error) {
	if sprintField == "" {
		return "", nil
	}

	var fields map[string]json.RawMessage

	if err := d.decodeFields(&fields); err != nil {
		return "", err
	}

	return sprintName(fields[sprintField]), nil
}

func (p *parentJSON) parent() *Parent {
	if p == nil || p.Key == "" {
		return nil
	}

	return &Parent{Key: p.Key, Summary: p.Fields.Summary}
}

func attachments(raw []attachmentJSON) []Attachment {
	items := make([]Attachment, 0, len(raw))

	for _, attachment := range raw {
		items = append(items, Attachment{
			ID:       attachment.ID,
			Filename: attachment.Filename,
			MimeType: attachment.MimeType,
			Size:     attachment.Size,
			Author:   attachment.Author,
			Created:  parseTime(attachment.Created),
		})
	}

	return items
}

func (r commentsJSON) comments() Comments {
	items := make([]Comment, 0, len(r.Comments))

	for _, comment := range r.Comments {
		items = append(items, Comment{
			ID:       comment.ID,
			Author:   comment.Author,
			Body:     document(comment.Body),
			Created:  parseTime(comment.Created),
			Updated:  parseTime(comment.Updated),
			MediaIDs: MediaIDs(comment.RenderedBody),
		})
	}

	return Comments{Total: r.Total, Items: items}
}

func document(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)

	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}

	return trimmed
}

func MediaIDs(html string) map[string]string {
	ids := map[string]string{}

	for _, tag := range htmlTagPattern.FindAllString(html, -1) {
		uuid := mediaServicesIDAttr.FindStringSubmatch(tag)
		attachment := attachmentContentID.FindStringSubmatch(tag)

		if uuid != nil && attachment != nil {
			ids[uuid[1]] = attachment[1]
		}
	}

	return ids
}

func decodeError(reason string) error {
	return fmt.Errorf("decode jira response: %s", reason)
}
