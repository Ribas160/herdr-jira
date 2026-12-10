package jira

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const errorBodyLimit = 64 << 10

type sourceReader struct {
	reader io.Reader
	err    error
}

func (s *sourceReader) Read(p []byte) (int, error) {
	n, err := s.reader.Read(p)

	if err != nil && !errors.Is(err, io.EOF) {
		s.err = err
	}

	return n, err
}

func (c *Client) Download(ctx context.Context, attachmentID string, dst io.Writer, limit int64) error {
	downloadCtx, cancel := context.WithTimeout(ctx, c.downloadTimeout)
	defer cancel()

	resp, err := c.openDownload(ctx, downloadCtx, attachmentID)

	if err != nil {
		return err
	}

	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return c.downloadError(resp)
	}

	if resp.ContentLength > limit {
		return ErrTooLarge
	}

	return c.copyLimited(ctx, dst, resp.Body, limit)
}

func (c *Client) openDownload(ctx, downloadCtx context.Context, attachmentID string) (*http.Response, error) {
	query := url.Values{"redirect": {"false"}}
	req, err := c.newRequest(downloadCtx, http.MethodGet, attachmentContentPath+url.PathEscape(attachmentID), query, nil)

	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "*/*")

	resp, err := c.http.Do(req)

	if err != nil {
		return nil, c.transportError(ctx, err)
	}

	return resp, nil
}

func (c *Client) downloadError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, errorBodyLimit))

	return c.apiError(response{status: resp.StatusCode, data: data})
}

func (c *Client) copyLimited(ctx context.Context, dst io.Writer, body io.Reader, limit int64) error {
	source := &sourceReader{reader: io.LimitReader(body, limit+1)}
	written, err := io.Copy(dst, source)

	if source.err != nil {
		return c.transportError(ctx, source.err)
	}

	if err != nil {
		return fmt.Errorf("write attachment: %w", err)
	}

	if written > limit {
		return ErrTooLarge
	}

	return nil
}
