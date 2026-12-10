package images

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/opener"
)

var (
	ErrPreviewFailed = errors.New("preview failed")
	ErrNoAttachment  = errors.New("media has no matching attachment")
)

type Chain struct {
	Site       string
	Cache      Cache
	Opener     opener.Opener
	Downloader Downloader
}

func (c Chain) Open(ctx context.Context, ref adf.ImageRef, mode Mode) (Mode, error) {
	if ref.ExternalURL != "" {
		return c.browse(ref.ExternalURL)
	}

	if ref.AttachmentID == "" {
		return "", ErrNoAttachment
	}

	if mode == Browser {
		return c.browse(c.AttachmentURL(ref.AttachmentID))
	}

	return c.preview(ctx, ref)
}

func (c Chain) AttachmentURL(attachmentID string) string {
	return jira.AttachmentURL(c.Site, attachmentID)
}

func EffectiveMode(ref adf.ImageRef, mode Mode) Mode {
	if ref.ExternalURL != "" {
		return Browser
	}

	if mode == Inline && !CanInline(ref) {
		return Preview
	}

	return mode
}

func (c Chain) preview(ctx context.Context, ref adf.ImageRef) (Mode, error) {
	path, err := c.Cache.Fetch(ctx, ref.AttachmentID, ref.Name, c.Downloader)

	if err == nil {
		err = c.Opener.Preview(path)
	}

	if err != nil {
		return c.fallback(ctx, ref, err)
	}

	return Preview, nil
}

func (c Chain) fallback(ctx context.Context, ref adf.ImageRef, cause error) (Mode, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	mode, err := c.browse(c.AttachmentURL(ref.AttachmentID))

	if err != nil {
		return mode, fmt.Errorf("%w: %w; %w", ErrPreviewFailed, cause, err)
	}

	return mode, fmt.Errorf("%w: %w", ErrPreviewFailed, cause)
}

func (c Chain) browse(rawURL string) (Mode, error) {
	if err := c.Opener.Browser(rawURL); err != nil {
		return "", err
	}

	return Browser, nil
}
