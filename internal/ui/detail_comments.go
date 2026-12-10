package ui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	commentIndent        = 1
	commentMargin        = 1
	maxCommentImageRows  = 10
	commentsOrderText    = " · newest first"
	noCommentsText       = "No comments"
	loadingCommentsText  = " Loading comments…"
	commentsFailedText   = "✗ Couldn't load comments: "
	editedText           = " · edited"
	moreCommentsFormat   = "↓ %s"
	commentAgoSuffix     = " ago"
	commentAuthorUnknown = "Unknown"
)

type commentBlock struct {
	top    int
	height int
	slots  []int
}

type commentsLayout struct {
	lines  []string
	slots  []imageSlot
	blocks []commentBlock
}

func (m *Model) commentWidth() int {
	return max(m.width-commentIndent-commentMargin, minDescription)
}

func (m *Model) renderComments(detail jira.Detail, height int) string {
	comments, ok := m.comments[m.detail.key]

	switch {
	case m.detail.commentsErr != nil:
		return m.errorBanner(commentsFailedText + errorReason(m.detail.commentsErr, m.session.Site) + ".")
	case !ok:
		return m.spinnerText(loadingCommentsText)
	case len(comments.Items) == 0:
		return m.styles.dim.Render(noCommentsText)
	}

	layout := m.commentsLayout(detail, comments)
	title := m.styles.dim.Render(countText(comments.Total, "comment") + commentsOrderText)
	content := title + "\n" + strings.Join(m.visibleComments(layout), "\n")

	return lipgloss.NewStyle().Height(height).MaxHeight(height).Render(content)
}

func (m *Model) commentsLayout(detail jira.Detail, comments jira.Comments) commentsLayout {
	var layout commentsLayout

	for index, comment := range comments.Items {
		layout.lines = append(layout.lines, "")
		layout = m.appendComment(layout, detail, comment, index == m.detail.comment)
	}

	if older := comments.Total - len(comments.Items); older > 0 {
		text := m.styles.dim.Render(countText(older, "older comment") + dotSeparator + hintText(m.keys.browser))
		layout.lines = append(layout.lines, "", m.commentRow(text, slotPaint{}))
	}

	return layout
}

func (m *Model) appendComment(layout commentsLayout, detail jira.Detail, comment jira.Comment, selected bool) commentsLayout {
	paint := m.commentPaint(selected)
	focus := -1

	if selected {
		focus = m.detail.commentFocus
	}

	lines, refs := m.renderCommentADF(detail, comment)
	body := m.layoutADF(lines, refs, m.commentWidth(), focus, paint)
	block := commentBlock{top: len(layout.lines)}
	layout.lines = append(layout.lines, m.commentRow(m.commentAuthor(comment, paint), paint))

	for _, slot := range body.slots {
		slot.top += block.top + 1
		slot.indent += commentIndent
		block.slots = append(block.slots, len(layout.slots))
		layout.slots = append(layout.slots, slot)
	}

	for _, line := range body.lines {
		layout.lines = append(layout.lines, m.commentRow(line, paint))
	}

	block.height = len(layout.lines) - block.top
	layout.blocks = append(layout.blocks, block)

	return layout
}

func (m *Model) commentPaint(selected bool) slotPaint {
	paint := slotPaint{card: m.styles.palette.Selection, maxRows: maxCommentImageRows, captionBeside: true}

	if selected {
		paint.background = m.styles.palette.Selection
		paint.card = m.styles.palette.Border
	}

	return paint
}

func (m *Model) commentAuthor(comment jira.Comment, paint slotPaint) string {
	author := userName(comment.Author, commentAuthorUnknown)
	meta := dotSeparator + shortAge(m.now().Sub(comment.Created)) + commentAgoSuffix

	if comment.Updated.After(comment.Created) {
		meta += editedText
	}

	return paint.over(m.styles.text.Bold(true)).Render(author) + paint.over(m.styles.dim).Render(meta)
}

func (m *Model) commentRow(content string, paint slotPaint) string {
	fill := paint.over(lipgloss.NewStyle())
	pad := max(m.width-commentIndent-lipgloss.Width(content), 0)

	return fill.Render(strings.Repeat(" ", commentIndent)) + content + fill.Render(strings.Repeat(" ", pad))
}

func (m *Model) commentsRoom(lines int) int {
	viewport := m.viewportHeight()

	if lines > viewport {
		return max(viewport-1, 0)
	}

	return viewport
}

func (m *Model) commentsScroll(layout commentsLayout) int {
	return clampScroll(m.detail.commentScroll, len(layout.lines), m.commentsRoom(len(layout.lines)))
}

func (m *Model) visibleComments(layout commentsLayout) []string {
	room := m.commentsRoom(len(layout.lines))
	scroll := m.commentsScroll(layout)
	end := min(scroll+room, len(layout.lines))
	visible := layout.lines[scroll:end]

	if hidden := hiddenComments(layout.blocks, end); hidden > 0 {
		more := fmt.Sprintf(moreCommentsFormat, countText(hidden, "more comment"))
		visible = append(visible, m.styles.dim.Render(more))
	}

	return visible
}

func hiddenComments(blocks []commentBlock, end int) int {
	hidden := 0

	for _, block := range blocks {
		if block.top+block.height > end {
			hidden++
		}
	}

	return hidden
}

func (m *Model) currentComments() (commentsLayout, bool) {
	detail, ok := m.shownDetail()

	if !ok || m.detail.section != sectionComments {
		return commentsLayout{}, false
	}

	comments, ok := m.comments[m.detail.key]

	if !ok || len(comments.Items) == 0 {
		return commentsLayout{}, false
	}

	return m.commentsLayout(detail, comments), true
}

func (m *Model) clampSelectedComment() {
	m.detail.clampComment(len(m.comments[m.detail.key].Items))
}

func (d *detailState) clampComment(count int) {
	if d.comment < count {
		return
	}

	d.comment, d.commentFocus = max(count-1, 0), 0
}

func (m *Model) moveComment(delta int) {
	layout, ok := m.currentComments()

	if !ok {
		return
	}

	room := m.commentsRoom(len(layout.lines))
	scroll := m.commentsScroll(layout)
	block := layout.blocks[m.detail.comment]
	next := m.detail.comment + delta

	switch {
	case delta > 0 && (block.top+block.height > scroll+room || next >= len(layout.blocks)):
		m.detail.commentScroll = clampScroll(scroll+1, len(layout.lines), room)
	case delta < 0 && (block.top < scroll || next < 0):
		m.detail.commentScroll = clampScroll(scroll-1, len(layout.lines), room)
	default:
		m.detail.comment, m.detail.commentFocus = next, 0
		m.detail.revealComment(layout.blocks[next], len(layout.lines), room)
	}
}

func (d *detailState) revealComment(block commentBlock, lines, room int) {
	scroll := d.commentScroll

	if block.top-1 < scroll {
		scroll = block.top - 1
	}

	if block.top+block.height > scroll+room {
		scroll = min(block.top+block.height-room, block.top)
	}

	d.commentScroll = clampScroll(scroll, lines, room)
}

func (m *Model) selectedCommentSlots() (commentsLayout, []int) {
	layout, ok := m.currentComments()

	if !ok {
		return layout, nil
	}

	return layout, layout.blocks[m.detail.comment].slots
}

func (m *Model) focusNextCommentImage() {
	_, slots := m.selectedCommentSlots()

	if len(slots) == 0 {
		return
	}

	m.detail.commentFocus = (m.detail.commentFocus + 1) % len(slots)
}

func (m *Model) openCommentImage() tea.Cmd {
	layout, slots := m.selectedCommentSlots()

	if m.detail.commentFocus >= len(slots) {
		return nil
	}

	return m.openImage(layout.slots[slots[m.detail.commentFocus]].ref)
}

func (m *Model) commentImages() []tea.Image {
	layout, ok := m.currentComments()

	if !ok {
		return nil
	}

	top := m.descriptionTop()
	room := m.commentsRoom(len(layout.lines))
	viewport := image.Rect(0, top, m.width, top+room)

	return placeSlots(layout.slots, image.Pt(0, top-m.commentsScroll(layout)), viewport)
}
