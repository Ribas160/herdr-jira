package ui

import (
	"context"
	"image"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/opener"
)

const (
	detailsColumnWidth = 38
	descriptionGap     = 3
	detailsLabelWidth  = 10
	maxInlineRows      = 20
	minDescription     = 20
	detailsTitle       = "DETAILS"
	descriptionTitle   = "DESCRIPTION"
)

type cellSize struct {
	width  int
	height int
}

type inlineImage struct {
	img image.Image
	err error
}

type inlineResult struct {
	id  string
	img image.Image
}

type imageSlot struct {
	ref    adf.ImageRef
	top    int
	height int
	indent int
	cols   int
	rows   int
	img    image.Image
}

type bodyLayout struct {
	lines []string
	slots []imageSlot
}

type slotPaint struct {
	background    color.Color
	card          color.Color
	maxRows       int
	captionBeside bool
}

func (p slotPaint) over(style lipgloss.Style) lipgloss.Style {
	if p.background == nil {
		return style
	}

	return style.Background(p.background)
}

func (p slotPaint) line(line adf.Line) string {
	var text strings.Builder

	for _, span := range line.Spans {
		text.WriteString(p.over(span.Style).Render(span.Text))
	}

	return text.String()
}

func (m *Model) descriptionWidth() int {
	return max(m.width-detailsColumnWidth-descriptionGap, minDescription)
}

func (m *Model) descriptionTop() int {
	return lipgloss.Height(m.renderHeader()) + 1
}

func (m *Model) viewportHeight() int {
	return max(m.bodyHeight()-1, 0)
}

func (m *Model) renderDescription(detail jira.Detail, height int) string {
	left := m.renderDetailsColumn(detail, height)
	right := m.renderDescriptionColumn(detail, height)

	return lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", descriptionGap), right)
}

func (m *Model) renderDetailsColumn(detail jira.Detail, height int) string {
	lines := []string{m.styles.dim.Bold(true).Render(detailsTitle)}

	for _, row := range m.detailsGrid(detail) {
		label := m.styles.dim.Render(adf.PadRight(row.label, detailsLabelWidth))
		lines = append(lines, label+row.style.Render(adf.Truncate(row.value, detailsColumnWidth-detailsLabelWidth)))
	}

	lines = append(lines, "", m.styles.blue.Render(keyHint(m.keys.status, "change status")))

	return lipgloss.NewStyle().Width(detailsColumnWidth).Height(height).MaxHeight(height).Render(strings.Join(lines, "\n"))
}

func (m *Model) detailsGrid(detail jira.Detail) []gridRow {
	priority, priorityStyle := m.priorityValue(detail.Priority)
	rows := []gridRow{
		{label: "Status", value: statusLabel(detail.Status), style: m.styles.category(detail.Status.Category)},
		{label: "Type", value: valueOr(detail.Type.Name), style: m.styles.text},
		{label: "Priority", value: priority, style: priorityStyle},
		{label: "Assignee", value: userName(detail.Assignee, unassignedText), style: m.styles.text},
		{label: "Reporter", value: userName(detail.Reporter, missingValue), style: m.styles.text},
	}

	if m.sprintField.value != "" {
		rows = append(rows, gridRow{label: "Sprint", value: valueOr(detail.Sprint), style: m.styles.text})
	}

	return append(rows,
		gridRow{label: "Parent", value: parentText(detail.Parent), style: m.styles.text},
		gridRow{label: "Labels", value: valueOr(strings.Join(detail.Labels, " ")), style: m.styles.teal},
		gridRow{label: "Created", value: m.ageText(detail.Created), style: m.styles.text},
		gridRow{label: "Updated", value: m.ageText(detail.Updated), style: m.styles.text},
	)
}

func parentText(parent *jira.Parent) string {
	if parent == nil {
		return missingValue
	}

	return strings.TrimSpace(parent.Key + " " + parent.Summary)
}

func (m *Model) renderDescriptionColumn(detail jira.Detail, height int) string {
	width := m.descriptionWidth()
	viewport := max(height-1, 0)
	layout := m.descriptionLayout(detail, width)
	scroll := clampScroll(m.detail.scroll, len(layout.lines), viewport)
	visible := layout.lines[scroll:min(scroll+viewport, len(layout.lines))]
	content := m.styles.dim.Bold(true).Render(descriptionTitle) + "\n" + strings.Join(visible, "\n")

	return lipgloss.NewStyle().Height(height).MaxHeight(height).Render(content)
}

func clampScroll(scroll, lines, viewport int) int {
	return min(max(scroll, 0), max(lines-viewport, 0))
}

func (m *Model) descriptionPaint() slotPaint {
	return slotPaint{card: m.styles.palette.Selection, maxRows: maxInlineRows}
}

func (m *Model) descriptionLayout(detail jira.Detail, width int) bodyLayout {
	lines, refs := m.renderDescriptionADF(detail, width)

	if len(lines) == 0 {
		return bodyLayout{lines: []string{m.styles.dim.Render(noDescriptionText)}}
	}

	return m.layoutADF(lines, refs, width, m.detail.focus, m.descriptionPaint())
}

func (m *Model) layoutADF(lines []adf.Line, refs []adf.ImageRef, width, focus int, paint slotPaint) bodyLayout {
	var layout bodyLayout

	for index, line := range lines {
		layout = m.appendLayoutLine(layout, line, refsAt(refs, index), width, focus, paint)
	}

	return layout
}

func refsAt(refs []adf.ImageRef, index int) []adf.ImageRef {
	var found []adf.ImageRef

	for _, ref := range refs {
		if ref.Index == index {
			found = append(found, ref)
		}
	}

	return found
}

func (m *Model) appendLayoutLine(layout bodyLayout, line adf.Line, refs []adf.ImageRef, width, focus int, paint slotPaint) bodyLayout {
	if len(refs) == 0 {
		layout.lines = append(layout.lines, paint.line(line))

		return layout
	}

	top := len(layout.lines)
	rendered, slot := m.renderImageSlot(line, refs[0], width, focus == len(layout.slots), paint)
	slot.top, slot.height = top, len(rendered)
	layout.lines = append(layout.lines, rendered...)
	layout.slots = append(layout.slots, slot)

	for _, ref := range refs[1:] {
		layout.slots = append(layout.slots, imageSlot{ref: ref, top: top, height: len(rendered)})
	}

	return layout
}

func (m *Model) renderImageSlot(line adf.Line, ref adf.ImageRef, width int, focused bool, paint slotPaint) ([]string, imageSlot) {
	prefix, ok := cardPrefix(line, ref)

	if !ok {
		return []string{paint.line(line)}, imageSlot{ref: ref}
	}

	indent := prefix.Width()
	loaded := m.inline[ref.AttachmentID]

	if m.displayMode(ref) == images.Inline && loaded.img != nil {
		return m.inlineSlot(prefix, ref, loaded.img, width-indent, focused, paint)
	}

	card := m.renderCard(ref, width-indent, focused, paint.card)

	return []string{paint.line(prefix) + card}, imageSlot{ref: ref, indent: indent}
}

func cardPrefix(line adf.Line, ref adf.ImageRef) (adf.Line, bool) {
	icon, _ := adf.CardText(ref)

	for index, span := range line.Spans {
		if span.Text == icon {
			return adf.Line{Spans: line.Spans[:index]}, true
		}
	}

	return adf.Line{}, false
}

func (m *Model) inlineSlot(prefix adf.Line, ref adf.ImageRef, img image.Image, width int, focused bool, paint slotPaint) ([]string, imageSlot) {
	cols, rows := images.Box(img, width, paint.maxRows, m.cellSize.width, m.cellSize.height)
	slot := imageSlot{ref: ref, indent: prefix.Width(), cols: cols, rows: rows, img: img}
	blank := paint.line(prefix)
	caption := paint.over(m.styles.dim.Bold(focused))
	text := ref.Name + imageDimensions(ref, img) + dotSeparator + keyHint(m.keys.openImage, "full size")
	lines := make([]string, 0, rows+1)

	for range rows {
		lines = append(lines, blank)
	}

	if paint.captionBeside {
		room := width - cols - 1
		lines[len(lines)-1] += paint.over(lipgloss.NewStyle()).Render(strings.Repeat(" ", cols+1)) + caption.Render(adf.Truncate(text, room))

		return lines, slot
	}

	return append(lines, blank+caption.Render(adf.Truncate(text, width))), slot
}

func imageDimensions(ref adf.ImageRef, img image.Image) string {
	width, height := ref.Width, ref.Height

	if width <= 0 || height <= 0 {
		bounds := img.Bounds()
		width, height = bounds.Dx(), bounds.Dy()
	}

	return adf.Dimensions(width, height)
}

func (m *Model) renderCard(ref adf.ImageRef, width int, focused bool, background color.Color) string {
	icon, label := adf.CardText(ref)
	action := m.cardAction(ref)
	suffix := ""

	if action != "" {
		suffix = dotSeparator + action
	}

	label = adf.Truncate(label, width-lipgloss.Width(icon)-lipgloss.Width(suffix))
	blue := m.styles.blue.Background(background).Bold(focused)
	text := m.styles.text.Background(background).Bold(focused)
	card := blue.Render(icon) + text.Render(label)

	if action == "" {
		return card
	}

	return card + text.Render(dotSeparator) + blue.Render(action)
}

func (m *Model) cardAction(ref adf.ImageRef) string {
	if ref.AttachmentID == "" && ref.ExternalURL == "" {
		return ""
	}

	switch m.displayMode(ref) {
	case images.Inline:
		return keyHint(m.keys.openImage, "full size")
	case images.Preview:
		return keyHint(m.keys.openImage, "preview")
	}

	return keyHint(m.keys.openImage, "open in browser")
}

func (m *Model) displayMode(ref adf.ImageRef) images.Mode {
	mode := images.EffectiveMode(ref, m.detail.mode)

	if mode == images.Inline && m.inline[ref.AttachmentID].err != nil {
		mode = images.Preview
	}

	if mode == images.Preview && !opener.CanPreview(m.platform, ref.Name, ref.MimeType) {
		return images.Browser
	}

	return mode
}

func (m *Model) currentLayout() (bodyLayout, bool) {
	detail, ok := m.shownDetail()

	if !ok || m.detail.section != sectionDescription {
		return bodyLayout{}, false
	}

	return m.descriptionLayout(detail, m.descriptionWidth()), true
}

func (m *Model) scrollDescription(delta int) {
	layout, ok := m.currentLayout()

	if !ok {
		return
	}

	m.detail.scroll = clampScroll(m.detail.scroll+delta, len(layout.lines), m.viewportHeight())
}

func (m *Model) focusNextImage() {
	layout, ok := m.currentLayout()

	if !ok || len(layout.slots) == 0 {
		return
	}

	m.detail.focus = (m.detail.focus + 1) % len(layout.slots)
	m.revealSlot(layout.slots[m.detail.focus], len(layout.lines))
}

func (m *Model) openDescriptionImage() tea.Cmd {
	layout, ok := m.currentLayout()

	if !ok || m.detail.focus >= len(layout.slots) {
		return nil
	}

	return m.openImage(layout.slots[m.detail.focus].ref)
}

func (m *Model) revealSlot(slot imageSlot, lines int) {
	viewport := m.viewportHeight()

	if slot.top < m.detail.scroll {
		m.detail.scroll = slot.top
	}

	if slot.top+slot.height > m.detail.scroll+viewport {
		m.detail.scroll = min(slot.top+slot.height-viewport, slot.top)
	}

	m.detail.scroll = clampScroll(m.detail.scroll, lines, viewport)
}

func (m *Model) detailImages() []tea.Image {
	if m.screen != screenDetail || m.detail == nil || m.detail.mode != images.Inline {
		return nil
	}

	switch m.detail.section {
	case sectionDescription:
		return m.descriptionImages()
	case sectionComments:
		return m.commentImages()
	}

	return nil
}

func (m *Model) descriptionImages() []tea.Image {
	layout, ok := m.currentLayout()

	if !ok {
		return nil
	}

	left, top := detailsColumnWidth+descriptionGap, m.descriptionTop()
	viewport := image.Rect(left, top, left+m.descriptionWidth(), top+m.viewportHeight())
	scroll := clampScroll(m.detail.scroll, len(layout.lines), m.viewportHeight())

	return placeSlots(layout.slots, image.Pt(left, top-scroll), viewport)
}

func placeSlots(slots []imageSlot, origin image.Point, viewport image.Rectangle) []tea.Image {
	var placed []tea.Image

	for _, slot := range slots {
		x, y := origin.X+slot.indent, origin.Y+slot.top
		box := image.Rect(x, y, x+slot.cols, y+slot.rows)

		if slot.img == nil || !box.Overlaps(viewport) {
			continue
		}

		clip := viewport
		placed = append(placed, tea.Image{Image: slot.img, Key: slot.ref.AttachmentID, X: x, Y: y, Width: slot.cols, Height: slot.rows, Clip: &clip})
	}

	return placed
}

func (m *Model) loadInlineImages() tea.Cmd {
	if m.detail.mode != images.Inline {
		return nil
	}

	var cmds []tea.Cmd

	for _, ref := range m.inlineRefs() {
		cmds = append(cmds, m.loadInline(ref))
	}

	return tea.Batch(cmds...)
}

func (m *Model) inlineRefs() []adf.ImageRef {
	detail, ok := m.details[m.detail.key]

	if !ok {
		return nil
	}

	_, refs := m.renderDescriptionADF(detail, m.descriptionWidth())

	for _, comment := range m.comments[m.detail.key].Items {
		_, commentRefs := m.renderCommentADF(detail, comment)
		refs = append(refs, commentRefs...)
	}

	return refs
}

func (m *Model) loadInline(ref adf.ImageRef) tea.Cmd {
	if _, seen := m.inline[ref.AttachmentID]; seen || !images.CanInline(ref) {
		return nil
	}

	m.inline[ref.AttachmentID] = inlineImage{}

	return m.fetchInline(ref)
}

func (m *Model) fetchInline(ref adf.ImageRef) tea.Cmd {
	cache, client := m.cache, m.session.Client
	load := func(ctx context.Context) (inlineResult, error) {
		img, err := cache.Decode(ctx, ref, client)

		return inlineResult{id: ref.AttachmentID, img: img}, err
	}

	return issue(m.requests, slotImage+slot(ref.AttachmentID), load)
}

func (m *Model) dropFailedInlineImages() {
	for id, loaded := range m.inline {
		if loaded.err != nil {
			delete(m.inline, id)
		}
	}
}

func (m *Model) handleInline(res response[inlineResult]) {
	m.inline[res.value.id] = inlineImage{img: res.value.img, err: res.err}
}
