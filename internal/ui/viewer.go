package ui

import (
	"context"
	"errors"
	"image"
	"slices"
	"strconv"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	viewerLabel      = "inline · Kitty graphics"
	viewerNameGap    = "  "
	openedIn         = " opened "
	openedBrowser    = " opened in the browser"
	couldNotOpenText = "✗ Couldn't open "
)

type viewerState struct {
	refs  []adf.ImageRef
	index int
}

type openResult struct {
	ref  adf.ImageRef
	mode images.Mode
}

func (m *Model) openImage(ref adf.ImageRef) tea.Cmd {
	if ref.AttachmentID == "" && ref.ExternalURL == "" {
		m.detail.section = sectionAttachments

		return nil
	}

	mode := m.displayMode(ref)

	if mode == images.Inline {
		return m.openViewer(ref)
	}

	return m.openExternally(ref, mode)
}

func (m *Model) openExternally(ref adf.ImageRef, mode images.Mode) tea.Cmd {
	chain := images.Chain{Site: m.session.Site, Cache: m.cache, Opener: m.opener, Downloader: m.session.Client}
	open := func(ctx context.Context) (openResult, error) {
		opened, err := chain.Open(ctx, ref, mode)

		return openResult{ref: ref, mode: opened}, err
	}

	return issue(m.requests, slotOpen+slot(ref.AttachmentID+ref.ExternalURL), open)
}

func (m *Model) handleOpen(res response[openResult]) {
	if errors.Is(res.err, context.Canceled) {
		return
	}

	m.toast = m.openToast(res.value, res.err)
}

func (m *Model) openToast(result openResult, err error) toast {
	name := refName(result.ref)

	switch {
	case err == nil && result.mode == images.Preview:
		return toast{text: m.previewedText(result.ref)}
	case err == nil:
		return toast{text: adf.ExternalIcon + name + openedBrowser}
	case errors.Is(err, images.ErrPreviewFailed) && result.mode == images.Browser:
		return toast{text: m.previewApp.failed + name + " ·" + openedBrowser, kind: toastError}
	}

	return toast{text: couldNotOpenText + name + ": " + errorReason(err, m.session.Site), kind: toastError}
}

func (m *Model) previewedText(ref adf.ImageRef) string {
	icon, _ := adf.CardText(ref)
	text := icon + ref.Name + openedIn + m.previewApp.in

	if !adf.IsImage(ref) {
		return text
	}

	return text + m.previewApp.imageHint
}

func refName(ref adf.ImageRef) string {
	if ref.ExternalURL != "" {
		return ref.ExternalURL
	}

	return ref.Name
}

func attachmentRef(attachment jira.Attachment) adf.ImageRef {
	return adf.ImageRef{AttachmentID: attachment.ID, Name: attachment.Filename, MimeType: attachment.MimeType}
}

func (m *Model) openViewer(ref adf.ImageRef) tea.Cmd {
	detail, _ := m.shownDetail()
	refs := viewerRefs(detail.Attachments)
	index := slices.IndexFunc(refs, func(candidate adf.ImageRef) bool {
		return candidate.AttachmentID == ref.AttachmentID
	})

	if index < 0 {
		refs, index = append([]adf.ImageRef{ref}, refs...), 0
	}

	m.viewer = &viewerState{refs: refs, index: index}
	m.screen = screenViewer

	return tea.Batch(m.loadInline(ref), m.spinner.Tick)
}

func viewerRefs(attachments []jira.Attachment) []adf.ImageRef {
	var refs []adf.ImageRef

	for _, attachment := range attachments {
		if ref := attachmentRef(attachment); images.CanInline(ref) {
			refs = append(refs, ref)
		}
	}

	return refs
}

func (m *Model) viewerRef() adf.ImageRef {
	return m.viewer.refs[m.viewer.index]
}

func (m *Model) closeViewer() {
	m.screen = screenDetail
	m.viewer = nil
}

func (m *Model) handleViewerKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.back):
		m.closeViewer()
	case key.Matches(msg, m.keys.previousImage):
		return m.stepViewer(-1)
	case key.Matches(msg, m.keys.followImage):
		return m.stepViewer(1)
	case key.Matches(msg, m.keys.previewImage):
		return m.openExternally(m.viewerRef(), images.Preview)
	case key.Matches(msg, m.keys.browser):
		return m.openExternally(m.viewerRef(), images.Browser)
	}

	return nil
}

func (m *Model) stepViewer(delta int) tea.Cmd {
	count := len(m.viewer.refs)
	m.viewer.index = (m.viewer.index + delta + count) % count

	return tea.Batch(m.loadInline(m.viewerRef()), m.spinner.Tick)
}

func (m *Model) renderViewerHeader() string {
	ref := m.viewerRef()
	name := m.styles.text.Bold(true).Render(ref.Name)
	meta := m.styles.dim.Render(m.viewerMeta(ref))
	right := m.styles.dim.Render(viewerLabel)
	room := m.width - lipgloss.Width(right) - 1

	return m.spread(lipgloss.NewStyle().MaxWidth(room).Render(name+viewerNameGap+meta), right) + "\n" + m.dividerLine(m.width)
}

func (m *Model) viewerMeta(ref adf.ImageRef) string {
	dimensions := ""

	if img := m.inline[ref.AttachmentID].img; img != nil {
		bounds := img.Bounds()
		dimensions = strconv.Itoa(bounds.Dx()) + "×" + strconv.Itoa(bounds.Dy())
	}

	position := "image " + strconv.Itoa(m.viewer.index+1) + " of " + strconv.Itoa(len(m.viewer.refs))

	return joinNonEmpty(dotSeparator, dimensions, m.attachmentSize(ref.AttachmentID), position, m.detail.key)
}

func (m *Model) attachmentSize(id string) string {
	detail, _ := m.shownDetail()

	for _, attachment := range detail.Attachments {
		if attachment.ID == id {
			return formatSize(attachment.Size)
		}
	}

	return ""
}

func (m *Model) renderViewerBody() string {
	ref := m.viewerRef()
	loaded := m.inline[ref.AttachmentID]

	switch {
	case loaded.err != nil:
		return m.styles.errText.Render(couldNotLoadText + ref.Name + ": " + errorReason(loaded.err, m.session.Site))
	case loaded.img == nil:
		return m.spinnerText(loadingText + ref.Name + "…")
	}

	return ""
}

func (m *Model) viewerImages() []tea.Image {
	ref := m.viewerRef()
	img := m.inline[ref.AttachmentID].img

	if img == nil {
		return nil
	}

	top, height := lipgloss.Height(m.renderHeader()), m.bodyHeight()
	cols, rows := images.Box(img, m.width, height, m.cellSize.width, m.cellSize.height)
	origin := image.Pt((m.width-cols)/2, top+(height-rows)/2)

	return []tea.Image{{Image: img, Key: ref.AttachmentID, X: origin.X, Y: origin.Y, Width: cols, Height: rows}}
}
