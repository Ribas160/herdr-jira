package images

import (
	"mime"
	"slices"
	"strings"

	"github.com/Ribas160/herdr-jira/internal/adf"
)

type Mode string

const (
	Auto    Mode = "auto"
	Inline  Mode = "inline"
	Preview Mode = "preview"
	Browser Mode = "browser"
)

func Resolve(setting string) Mode {
	switch Mode(strings.TrimSpace(setting)) {
	case Inline:
		return Inline
	case Browser:
		return Browser
	}

	return Preview
}

func CanInline(ref adf.ImageRef) bool {
	if ref.AttachmentID == "" || ref.ExternalURL != "" {
		return false
	}

	mediaType, _, err := mime.ParseMediaType(ref.MimeType)

	if err != nil {
		return false
	}

	format, isImage := strings.CutPrefix(mediaType, "image/")

	return isImage && slices.Contains(decodableFormats, format)
}
