package jira

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	apiPath               = "/rest/api/3"
	attachmentContentPath = "/attachment/content/"
	RequestTimeout        = 15 * time.Second
	downloadTimeout       = 60 * time.Second
	defaultRetryWait      = time.Second
	maxRetryWait          = 10 * time.Second
	redactedText          = "[redacted]"
	responseLimit         = 32 << 20
)

type waitFunc func(ctx context.Context, d time.Duration) error

type retryNoticeKey struct{}

type Client struct {
	baseURL         string
	email           string
	token           string
	http            *http.Client
	timeout         time.Duration
	downloadTimeout time.Duration
	wait            waitFunc
}

type response struct {
	status     int
	retryAfter time.Duration
	data       []byte
}

func NewClient(site, email, token string) *Client {
	return &Client{
		baseURL:         SiteURL(site, apiPath),
		email:           email,
		token:           token,
		http:            &http.Client{CheckRedirect: keepRedirect},
		timeout:         RequestTimeout,
		downloadTimeout: downloadTimeout,
		wait:            sleep,
	}
}

func SiteURL(site, path string) string {
	return "https://" + site + path
}

func AttachmentURL(site, attachmentID string) string {
	return SiteURL(site, apiPath+attachmentContentPath+url.PathEscape(attachmentID))
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	payload, err := encodeBody(body)

	if err != nil {
		return err
	}

	resp, err := c.attempt(ctx, method, path, query, payload)

	if err == nil && resp.status == http.StatusTooManyRequests {
		resp, err = c.retry(ctx, method, path, query, payload, resp.retryAfter)
	}

	if err != nil {
		return err
	}

	return c.decode(resp, out)
}

func WithRetryNotice(ctx context.Context, notice func(wait time.Duration)) context.Context {
	return context.WithValue(ctx, retryNoticeKey{}, notice)
}

func AnnounceRetry(ctx context.Context, wait time.Duration) {
	notice, ok := ctx.Value(retryNoticeKey{}).(func(time.Duration))

	if ok {
		notice(wait)
	}
}

func (c *Client) retry(ctx context.Context, method, path string, query url.Values, payload []byte, after time.Duration) (response, error) {
	AnnounceRetry(ctx, after)

	if err := c.wait(ctx, after); err != nil {
		return response{}, err
	}

	return c.attempt(ctx, method, path, query, payload)
}

func (c *Client) attempt(ctx context.Context, method, path string, query url.Values, payload []byte) (response, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := c.newRequest(attemptCtx, method, path, query, payload)

	if err != nil {
		return response{}, err
	}

	resp, err := c.http.Do(req)

	if err != nil {
		return response{}, c.transportError(ctx, err)
	}

	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit))

	if err != nil {
		return response{}, c.transportError(ctx, err)
	}

	return response{status: resp.StatusCode, retryAfter: parseRetryAfter(resp.Header.Get("Retry-After")), data: data}, nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, query url.Values, payload []byte) (*http.Request, error) {
	target := c.baseURL + path

	if len(query) > 0 {
		target += "?" + query.Encode()
	}

	var body io.Reader

	if payload != nil {
		body = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, target, body)

	if err != nil {
		return nil, fmt.Errorf("build jira request: %s", c.scrub(err.Error()))
	}

	req.SetBasicAuth(c.email, c.token)
	req.Header.Set("Accept", "application/json")

	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

func (c *Client) transportError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	if isTimeout(err) {
		return ErrTimeout
	}

	return fmt.Errorf("%w: %s", ErrNetwork, c.scrub(err.Error()))
}

func (c *Client) decode(resp response, out any) error {
	if resp.status < 200 || resp.status > 299 {
		return c.apiError(resp)
	}

	if out == nil || len(bytes.TrimSpace(resp.data)) == 0 {
		return nil
	}

	if err := json.Unmarshal(cleanJSON(resp.data), out); err != nil {
		return decodeError(c.scrub(err.Error()))
	}

	return nil
}

func (c *Client) apiError(resp response) error {
	var body errorBody

	_ = json.Unmarshal(cleanJSON(resp.data), &body)

	apiErr := &APIError{Status: resp.status}

	for _, message := range body.ErrorMessages {
		apiErr.Messages = append(apiErr.Messages, c.scrub(message))
	}

	for field, message := range body.Errors {
		if apiErr.FieldErrors == nil {
			apiErr.FieldErrors = map[string]string{}
		}

		apiErr.FieldErrors[field] = c.scrub(message)
	}

	return apiErr
}

func (c *Client) scrub(text string) string {
	if c.token == "" {
		return text
	}

	credentials := base64.StdEncoding.EncodeToString([]byte(c.email + ":" + c.token))
	text = strings.ReplaceAll(text, credentials, redactedText)

	return strings.ReplaceAll(text, c.token, redactedText)
}

func encodeBody(body any) ([]byte, error) {
	if body == nil {
		return nil, nil
	}

	payload, err := json.Marshal(body)

	if err != nil {
		return nil, fmt.Errorf("encode jira request: %w", err)
	}

	return payload, nil
}

func isTimeout(err error) bool {
	var netErr net.Error

	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

func parseRetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))

	if err != nil || seconds < 0 {
		return defaultRetryWait
	}

	return min(time.Duration(seconds)*time.Second, maxRetryWait)
}

func keepRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
