package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	sprintField = "customfield_10020"
	imageWidth  = 480
	imageHeight = 270
	pdfStub     = "%PDF-1.4\n%demo\n"
)

type ticket struct {
	detail   jira.Detail
	comments []jira.Comment
}

type fakeJira struct {
	mu      sync.Mutex
	now     func() time.Time
	tickets []*ticket
}

func newFakeJira(now func() time.Time) *fakeJira {
	return &fakeJira{now: now, tickets: sampleTickets(now())}
}

func (f *fakeJira) Myself(context.Context) (jira.User, error) {
	return *alice, nil
}

func (f *fakeJira) Search(_ context.Context, jql, pageToken string, limit int) (jira.Page, error) {
	if pageToken != "" {
		return jira.Page{}, nil
	}

	found := f.find(jql)
	slices.SortFunc(found, func(a, b jira.Issue) int {
		return b.Updated.Compare(a.Updated)
	})

	return jira.Page{Issues: found[:min(limit, len(found))]}, nil
}

func (f *fakeJira) Count(_ context.Context, where string) (int, error) {
	return len(f.find(where)), nil
}

func (f *fakeJira) find(jql string) []jira.Issue {
	f.mu.Lock()
	defer f.mu.Unlock()

	var found []jira.Issue

	for _, t := range f.tickets {
		if matches(jql, t.detail, alice.AccountID) {
			found = append(found, t.issue())
		}
	}

	return found
}

func (f *fakeJira) Projects(context.Context) ([]jira.Project, error) {
	return projects, nil
}

func (f *fakeJira) Statuses(context.Context) ([]jira.Status, error) {
	return statuses, nil
}

func (f *fakeJira) SprintField(context.Context) (string, error) {
	return sprintField, nil
}

func (f *fakeJira) Issue(_ context.Context, key, _ string) (jira.Detail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, err := f.ticket(key)

	if err != nil {
		return jira.Detail{}, err
	}

	detail := t.detail
	detail.Issue = t.issue()

	return detail, nil
}

func (f *fakeJira) Comments(_ context.Context, key string) (jira.Comments, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, err := f.ticket(key)

	if err != nil {
		return jira.Comments{}, err
	}

	return jira.Comments{Total: len(t.comments), Items: slices.Clone(t.comments)}, nil
}

func (f *fakeJira) Download(_ context.Context, attachmentID string, dst io.Writer, _ int64) error {
	attachment, ok := f.attachment(attachmentID)

	if !ok {
		return jira.ErrNotFound
	}

	if !strings.HasPrefix(attachment.MimeType, "image/") {
		_, err := io.WriteString(dst, pdfStub)

		return err
	}

	return png.Encode(dst, gradient(imageWidth, imageHeight))
}

func (f *fakeJira) attachment(id string) (jira.Attachment, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, t := range f.tickets {
		for _, attachment := range t.detail.Attachments {
			if attachment.ID == id {
				return attachment, true
			}
		}
	}

	return jira.Attachment{}, false
}

func (f *fakeJira) SearchUsers(_ context.Context, text string) ([]jira.User, error) {
	var found []jira.User

	for _, person := range people {
		if containsFold(person.DisplayName, text) {
			found = append(found, *person)
		}
	}

	return found, nil
}

func (f *fakeJira) Transitions(_ context.Context, key string) ([]jira.Transition, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, err := f.ticket(key)

	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(sampleTransitions(), func(tr jira.Transition) bool {
		return tr.To == t.detail.Status
	}), nil
}

func (f *fakeJira) DoTransition(_ context.Context, key, id string, _ []jira.FieldValue, comment string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	t, err := f.ticket(key)

	if err != nil {
		return err
	}

	i := slices.IndexFunc(sampleTransitions(), func(tr jira.Transition) bool {
		return tr.ID == id
	})

	if i < 0 {
		return errors.New("no such transition")
	}

	t.detail.Status = sampleTransitions()[i].To
	t.detail.Updated = f.now()

	if comment != "" {
		t.comments = append([]jira.Comment{newComment(alice, f.now(), comment)}, t.comments...)
	}

	return nil
}

func (f *fakeJira) ticket(key string) (*ticket, error) {
	for _, t := range f.tickets {
		if strings.EqualFold(t.detail.Key, key) {
			return t, nil
		}
	}

	return nil, jira.ErrNotFound
}

func (t *ticket) issue() jira.Issue {
	issue := t.detail.Issue
	issue.CommentCount = len(t.comments)
	issue.AttachmentCount = len(t.detail.Attachments)

	return issue
}

func gradient(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(137 * x / width), G: uint8(180 * y / height), B: 250, A: 255})
		}
	}

	return img
}
