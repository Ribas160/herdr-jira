package opener

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	darwin      = "darwin"
	windows     = "windows"
	launchGrace = time.Second
)

var (
	ErrUnsupportedURL  = errors.New("only http and https URLs open in the browser")
	ErrUnsupportedFile = errors.New("only images, PDFs and plain text open in the default viewer")
)

var passiveExtensions = []string{".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".tif", ".tiff", ".pdf", ".txt", ".log"}

type CommandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

type Opener interface {
	Browser(rawURL string) error
	Preview(path string) error
}

type launcher struct {
	name string
	args []string
}

type System struct {
	goos    string
	command CommandFunc
	grace   time.Duration
	browser launcher
	preview launcher
}

// Windows uses rundll32 rather than `cmd /c start`: cmd would interpret `&` and other metacharacters in URLs.
func New(goos string, command CommandFunc) *System {
	system := &System{goos: goos, command: command, grace: launchGrace}

	switch goos {
	case darwin:
		system.browser = launcher{name: "open"}
		system.preview = launcher{name: "qlmanage", args: []string{"-p"}}
	case windows:
		system.browser = launcher{name: "rundll32", args: []string{"url.dll,FileProtocolHandler"}}
		system.preview = system.browser
	default:
		system.browser = launcher{name: "xdg-open"}
		system.preview = system.browser
	}

	return system
}

func UsesQuickLook(goos string) bool {
	return goos == darwin
}

// Off macOS the preview hands the file to the system's default handler, which would run scripts and
// executables, so only passive types go there; Quick Look never runs anything.
func CanPreview(goos, name, mimeType string) bool {
	if goos == darwin {
		return true
	}

	return slices.Contains(passiveExtensions, strings.ToLower(filepath.Ext(name))) && isPassiveMIME(mimeType)
}

func isPassiveMIME(mimeType string) bool {
	if mimeType == "" {
		return true
	}

	mediaType, _, err := mime.ParseMediaType(mimeType)

	if err != nil {
		return false
	}

	kind, subtype, _ := strings.Cut(mediaType, "/")

	return (kind == "image" && subtype != "svg+xml") || mediaType == "application/pdf" || mediaType == "text/plain"
}

func (s *System) Browser(rawURL string) error {
	if !isWebURL(rawURL) {
		return ErrUnsupportedURL
	}

	if err := s.launch(s.browser, rawURL); err != nil {
		return fmt.Errorf("open in browser: %w", err)
	}

	return nil
}

func (s *System) Preview(path string) error {
	if !CanPreview(s.goos, path, "") {
		return fmt.Errorf("preview: %w", ErrUnsupportedFile)
	}

	if err := s.launch(s.preview, path); err != nil {
		return fmt.Errorf("preview: %w", err)
	}

	return nil
}

// Viewers may block until their window closes (qlmanage, xdg-open's generic fallback) and some exit 0
// even when they fail, so only a start error or an early non-zero exit counts as a failure.
func (s *System) launch(app launcher, target string) error {
	cmd := s.command(context.Background(), app.name, append(slices.Clone(app.args), target)...)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", app.name, err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	return s.earlyExit(app.name, done)
}

func (s *System) earlyExit(name string, done <-chan error) error {
	timer := time.NewTimer(s.grace)
	defer timer.Stop()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}

		return nil
	case <-timer.C:
		return nil
	}
}

func isWebURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)

	if err != nil || parsed.Host == "" {
		return false
	}

	return parsed.Scheme == "http" || parsed.Scheme == "https"
}
