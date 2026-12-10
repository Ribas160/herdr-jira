package ui

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	descriptionSource   = "description"
	commentSourcePrefix = "comment:"
)

type renderedADF struct {
	doc         json.RawMessage
	attachments []jira.Attachment
	mediaIDs    map[string]string
	width       int
	lines       []adf.Line
	refs        []adf.ImageRef
}

func (r renderedADF) matches(doc json.RawMessage, attachments []jira.Attachment, mediaIDs map[string]string, width int) bool {
	return r.width == width && bytes.Equal(r.doc, doc) && slices.Equal(r.attachments, attachments) && maps.Equal(r.mediaIDs, mediaIDs)
}

func (m *Model) renderADF(source string, doc json.RawMessage, attachments []jira.Attachment, mediaIDs map[string]string, width int) ([]adf.Line, []adf.ImageRef) {
	if cached, ok := m.adfRenders[source]; ok && cached.matches(doc, attachments, mediaIDs, width) {
		return cached.lines, cached.refs
	}

	lines, refs := adf.Render(doc, attachments, mediaIDs, width, m.styles.adf)
	m.adfRenders[source] = renderedADF{doc: doc, attachments: attachments, mediaIDs: mediaIDs, width: width, lines: lines, refs: refs}

	return lines, refs
}

func (m *Model) renderDescriptionADF(detail jira.Detail, width int) ([]adf.Line, []adf.ImageRef) {
	return m.renderADF(descriptionSource, detail.Description, detail.Attachments, detail.MediaIDs, width)
}

func (m *Model) renderCommentADF(detail jira.Detail, comment jira.Comment) ([]adf.Line, []adf.ImageRef) {
	return m.renderADF(commentSourcePrefix+comment.ID, comment.Body, detail.Attachments, comment.MediaIDs, m.commentWidth())
}
