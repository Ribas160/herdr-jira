package adf

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	imageIcon          = "▣ "
	fileIcon           = "▤ "
	ExternalIcon       = "↗ "
	dimensionSeparator = " · "
	unmatchedLabel     = "attachment"
)

func (r renderer) mediaBlock(node Node, f frame) output {
	var out output

	for _, child := range node.Content {
		if child.Type == "media" {
			out.append(r.media(child, f))

			continue
		}

		out.append(r.blocks([]Node{child}, frame{width: f.width, base: r.styles.Dim}))
	}

	return out
}

func (r renderer) media(node Node, f frame) output {
	ref := r.imageRef(node)

	var out output
	out.addImage(r.card(ref, f.width), ref)

	return out
}

func (r renderer) imageRef(node Node) ImageRef {
	if node.attrString("type") == "external" {
		return ImageRef{ExternalURL: node.attrString("url")}
	}

	attachment, ok := r.attachmentFor(node)

	if !ok {
		return ImageRef{}
	}

	width, _ := node.attrInt("width")
	height, _ := node.attrInt("height")

	return ImageRef{
		AttachmentID: attachment.ID,
		Name:         attachment.Filename,
		MimeType:     attachment.MimeType,
		Width:        width,
		Height:       height,
	}
}

func (r renderer) attachmentFor(node Node) (jira.Attachment, bool) {
	if attachment, ok := r.attachmentByName(node.attrString("alt")); ok {
		return attachment, true
	}

	id, ok := r.mediaIDs[node.attrString("id")]

	if !ok {
		return jira.Attachment{}, false
	}

	return r.attachmentByID(id)
}

func (r renderer) attachmentByName(name string) (jira.Attachment, bool) {
	var found jira.Attachment
	ok := false

	for _, attachment := range r.attachments {
		if name == "" || attachment.Filename != name {
			continue
		}

		if !ok || attachment.Created.After(found.Created) {
			found = attachment
			ok = true
		}
	}

	return found, ok
}

func (r renderer) attachmentByID(id string) (jira.Attachment, bool) {
	for _, attachment := range r.attachments {
		if attachment.ID == id {
			return attachment, true
		}
	}

	return jira.Attachment{}, false
}

func (r renderer) card(ref ImageRef, width int) Line {
	icon, label := CardText(ref)
	text := Truncate(label, width-lipgloss.Width(icon))

	return Line{Spans: []Span{{Text: icon, Style: r.styles.CardIcon}, {Text: text, Style: r.styles.Card}}}
}

func CardText(ref ImageRef) (icon, label string) {
	switch {
	case ref.ExternalURL != "":
		return ExternalIcon, ref.ExternalURL
	case ref.AttachmentID == "":
		return imageIcon, unmatchedLabel
	case IsImage(ref):
		return imageIcon, ref.Name + Dimensions(ref.Width, ref.Height)
	}

	return fileIcon, ref.Name + Dimensions(ref.Width, ref.Height)
}

func IsImage(ref ImageRef) bool {
	return strings.HasPrefix(ref.MimeType, "image/")
}

func Dimensions(width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	return dimensionSeparator + strconv.Itoa(width) + "×" + strconv.Itoa(height)
}
