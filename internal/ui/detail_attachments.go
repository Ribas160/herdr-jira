package ui

import (
	"fmt"
	"mime"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	attachmentIconWidth   = 2
	attachmentSizeWidth   = 9
	attachmentTypeWidth   = 12
	attachmentAuthorWidth = 19
	attachmentActionWidth = 22
	attachmentGap         = 2
	attachmentTrailWidth  = 3
	attachmentFixedWidth  = attachmentIconWidth + attachmentSizeWidth + attachmentTypeWidth + attachmentAuthorWidth + attachmentActionWidth + 3*attachmentGap + attachmentTrailWidth
	noAttachmentsText     = "No attachments"
	kilobyte              = 1 << 10
	megabyte              = 1 << 20
)

func (m *Model) renderAttachments(detail jira.Detail, height int) string {
	if len(detail.Attachments) == 0 {
		return m.styles.dim.Render(noAttachmentsText)
	}

	viewport := max(height-1, 0)
	start := clampScroll(m.detail.attachmentScroll, len(detail.Attachments), viewport)
	end := min(start+viewport, len(detail.Attachments))
	lines := []string{m.styles.dim.Render(m.attachmentsTitle(len(detail.Attachments)))}

	for index := start; index < end; index++ {
		lines = append(lines, m.renderAttachment(detail.Attachments[index], index == m.detail.attachment))
	}

	return strings.Join(lines, "\n")
}

func (m *Model) attachmentsTitle(count int) string {
	return countText(count, "attachment") + dotSeparator + "images open " + m.modeText(m.detail.mode)
}

func countText(count int, unit string) string {
	if count == 1 {
		return "1 " + unit
	}

	return fmt.Sprintf("%d %ss", count, unit)
}

func (m *Model) modeText(mode images.Mode) string {
	switch mode {
	case images.Inline:
		return "inline (Kitty graphics)"
	case images.Browser:
		return "in the browser"
	}

	return m.previewApp.in
}

func (m *Model) renderAttachment(attachment jira.Attachment, selected bool) string {
	painter := rowPainter{selected: selected, background: m.styles.palette.Selection}
	ref := attachmentRef(attachment)
	icon, _ := adf.CardText(ref)
	author := userName(attachment.Author, missingValue) + dotSeparator + shortAge(m.now().Sub(attachment.Created)) + " ago"

	return painter.line(
		segment{text: icon, width: attachmentIconWidth, style: m.styles.blue},
		segment{text: attachment.Filename, width: max(m.width-attachmentFixedWidth, 1), style: m.styles.text},
		segment{text: formatSize(attachment.Size), width: attachmentSizeWidth, style: m.styles.dim, right: true},
		gap(attachmentGap),
		segment{text: fileType(attachment), width: attachmentTypeWidth, style: m.styles.dim},
		gap(attachmentGap),
		segment{text: author, width: attachmentAuthorWidth, style: m.styles.dim},
		gap(attachmentGap),
		segment{text: m.cardAction(ref), width: attachmentActionWidth, style: m.styles.blue, right: true},
		gap(attachmentTrailWidth),
	)
}

func formatSize(size int64) string {
	switch {
	case size < kilobyte:
		return fmt.Sprintf("%d B", size)
	case size < megabyte:
		return fmt.Sprintf("%d KB", (size+kilobyte/2)/kilobyte)
	}

	return fmt.Sprintf("%.1f MB", float64(size)/megabyte)
}

func fileType(attachment jira.Attachment) string {
	mediaType, _, _ := mime.ParseMediaType(attachment.MimeType)
	kind, subtype, _ := strings.Cut(mediaType, "/")

	if kind == "image" {
		return strings.ToUpper(subtype) + " image"
	}

	if extension := strings.TrimPrefix(filepath.Ext(attachment.Filename), "."); extension != "" {
		return strings.ToUpper(extension)
	}

	return strings.ToUpper(subtype)
}

func (m *Model) moveAttachment(delta int) {
	detail, ok := m.shownDetail()

	if !ok || len(detail.Attachments) == 0 {
		return
	}

	m.detail.moveAttachment(delta, len(detail.Attachments), m.viewportHeight())
}

func (d *detailState) moveAttachment(delta, count, viewport int) {
	d.attachment = min(max(d.attachment+delta, 0), count-1)

	if d.attachment < d.attachmentScroll {
		d.attachmentScroll = d.attachment
	}

	if d.attachment >= d.attachmentScroll+viewport {
		d.attachmentScroll = d.attachment - viewport + 1
	}
}

func (m *Model) openAttachment() tea.Cmd {
	attachment, ok := m.selectedAttachment()

	if !ok {
		return nil
	}

	return m.openImage(attachmentRef(attachment))
}

func (m *Model) selectedAttachment() (jira.Attachment, bool) {
	detail, ok := m.shownDetail()

	if !ok || m.detail.attachment >= len(detail.Attachments) {
		return jira.Attachment{}, false
	}

	return detail.Attachments[m.detail.attachment], true
}
