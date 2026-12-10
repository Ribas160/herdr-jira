package images

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	testSite      = "acme.atlassian.net"
	attachmentURL = "https://acme.atlassian.net/rest/api/3/attachment/content/10001"
	imageBytes    = "png-bytes"
)

type fakeOpener struct {
	browsed    []string
	previewed  []string
	browserErr error
	previewErr error
}

func (f *fakeOpener) Browser(rawURL string) error {
	f.browsed = append(f.browsed, rawURL)

	return f.browserErr
}

func (f *fakeOpener) Preview(path string) error {
	f.previewed = append(f.previewed, path)

	return f.previewErr
}

type fakeDownloader struct {
	calls []string
	data  string
	err   error
}

func (f *fakeDownloader) Download(ctx context.Context, attachmentID string, dst io.Writer, limit int64) error {
	f.calls = append(f.calls, attachmentID)

	if limit != MaxDownload {
		return errors.New("unexpected limit")
	}

	if _, err := io.WriteString(dst, f.data); err != nil {
		return err
	}

	if f.err != nil {
		return f.err
	}

	return ctx.Err()
}

func pngRef() adf.ImageRef {
	return adf.ImageRef{AttachmentID: "10001", Name: "screen.png", MimeType: "image/png"}
}

func webpRef() adf.ImageRef {
	return adf.ImageRef{AttachmentID: "10001", Name: "photo.webp", MimeType: "image/webp"}
}

func newChain(t *testing.T) (Chain, *fakeOpener, *fakeDownloader) {
	t.Helper()

	open := &fakeOpener{}
	download := &fakeDownloader{data: imageBytes}
	chain := Chain{Site: testSite, Cache: NewCache(t.TempDir()), Opener: open, Downloader: download}

	return chain, open, download
}

func TestResolve(t *testing.T) {
	tests := []struct {
		setting string
		want    Mode
	}{
		{"auto", Preview},
		{"", Preview},
		{"inline", Inline},
		{"preview", Preview},
		{"browser", Browser},
		{" browser ", Browser},
		{"sixel", Preview},
	}

	for _, tt := range tests {
		if got := Resolve(tt.setting); got != tt.want {
			t.Errorf("Resolve(%q) = %q, want %q", tt.setting, got, tt.want)
		}
	}
}

func TestCanInline(t *testing.T) {
	tests := []struct {
		name string
		ref  adf.ImageRef
		want bool
	}{
		{"png", pngRef(), true},
		{"jpeg", adf.ImageRef{AttachmentID: "1", MimeType: "image/jpeg"}, true},
		{"gif", adf.ImageRef{AttachmentID: "1", MimeType: "image/gif"}, true},
		{"png with charset", adf.ImageRef{AttachmentID: "1", MimeType: "image/png;charset=UTF-8"}, true},
		{"upper case", adf.ImageRef{AttachmentID: "1", MimeType: "IMAGE/PNG"}, true},
		{"webp", webpRef(), false},
		{"pdf", adf.ImageRef{AttachmentID: "1", MimeType: "application/pdf"}, false},
		{"no mime type", adf.ImageRef{AttachmentID: "1"}, false},
		{"external", adf.ImageRef{ExternalURL: "https://example.com/a.png", MimeType: "image/png"}, false},
		{"unmatched", adf.ImageRef{MimeType: "image/png"}, false},
	}

	for _, tt := range tests {
		if got := CanInline(tt.ref); got != tt.want {
			t.Errorf("CanInline(%s) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestEffectiveMode(t *testing.T) {
	external := adf.ImageRef{ExternalURL: "https://example.com/a.png"}
	tests := []struct {
		name string
		ref  adf.ImageRef
		mode Mode
		want Mode
	}{
		{"inline png", pngRef(), Inline, Inline},
		{"inline webp", webpRef(), Inline, Preview},
		{"inline pdf", adf.ImageRef{AttachmentID: "1", MimeType: "application/pdf"}, Inline, Preview},
		{"preview png", pngRef(), Preview, Preview},
		{"browser override", pngRef(), Resolve("browser"), Browser},
		{"external inline", external, Inline, Browser},
		{"external preview", external, Preview, Browser},
	}

	for _, tt := range tests {
		if got := EffectiveMode(tt.ref, tt.mode); got != tt.want {
			t.Errorf("EffectiveMode(%s) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestOpenInlineWebPNeverInline(t *testing.T) {
	chain, open, _ := newChain(t)
	mode, err := chain.Open(t.Context(), webpRef(), Inline)

	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	if mode != Preview || len(open.previewed) != 1 {
		t.Errorf("Open() = %s, previewed %v, want preview", mode, open.previewed)
	}
}

func TestOpenPreview(t *testing.T) {
	chain, open, download := newChain(t)
	mode, err := chain.Open(t.Context(), pngRef(), Preview)

	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	want := chain.Cache.Path("10001", "screen.png")

	if mode != Preview {
		t.Errorf("Open() = %s, want preview", mode)
	}

	if !reflect.DeepEqual(open.previewed, []string{want}) || len(open.browsed) != 0 {
		t.Errorf("Open() previewed %v, browsed %v", open.previewed, open.browsed)
	}

	if !reflect.DeepEqual(download.calls, []string{"10001"}) {
		t.Errorf("Open() downloads = %v", download.calls)
	}
}

func TestOpenAutoIsPreview(t *testing.T) {
	chain, open, _ := newChain(t)
	mode, err := chain.Open(t.Context(), pngRef(), Resolve("auto"))

	if err != nil || mode != Preview || len(open.previewed) != 1 {
		t.Errorf("Open(auto) = %s, %v, previewed %v", mode, err, open.previewed)
	}
}

func TestOpenBrowserMode(t *testing.T) {
	chain, open, download := newChain(t)
	mode, err := chain.Open(t.Context(), pngRef(), Browser)

	if err != nil || mode != Browser {
		t.Fatalf("Open() = %s, %v, want browser", mode, err)
	}

	if !reflect.DeepEqual(open.browsed, []string{attachmentURL}) || len(download.calls) != 0 {
		t.Errorf("Open() browsed %v, downloads %v", open.browsed, download.calls)
	}
}

func TestOpenExternalAlwaysBrowser(t *testing.T) {
	ref := adf.ImageRef{ExternalURL: "https://example.com/diagram.png"}

	for _, mode := range []Mode{Inline, Preview, Browser} {
		chain, open, download := newChain(t)
		got, err := chain.Open(t.Context(), ref, mode)

		if err != nil || got != Browser {
			t.Errorf("Open(external, %s) = %s, %v", mode, got, err)
		}

		if !reflect.DeepEqual(open.browsed, []string{ref.ExternalURL}) || len(download.calls) != 0 {
			t.Errorf("Open(external, %s) browsed %v, downloads %v", mode, open.browsed, download.calls)
		}
	}
}

func TestOpenUnmatched(t *testing.T) {
	chain, open, download := newChain(t)
	_, err := chain.Open(t.Context(), adf.ImageRef{}, Preview)

	if !errors.Is(err, ErrNoAttachment) {
		t.Errorf("Open() error = %v, want ErrNoAttachment", err)
	}

	if len(open.browsed)+len(open.previewed)+len(download.calls) != 0 {
		t.Errorf("Open() opened or downloaded something")
	}
}

func TestOpenPreviewFailureFallsBackToBrowser(t *testing.T) {
	chain, open, _ := newChain(t)
	open.previewErr = errors.New("start qlmanage: not found")
	mode, err := chain.Open(t.Context(), pngRef(), Preview)

	if !errors.Is(err, ErrPreviewFailed) {
		t.Fatalf("Open() error = %v, want ErrPreviewFailed", err)
	}

	if mode != Browser || !reflect.DeepEqual(open.browsed, []string{attachmentURL}) {
		t.Errorf("Open() = %s, browsed %v, want browser fallback", mode, open.browsed)
	}
}

func TestOpenDownloadTooLargeDiscardsPartialData(t *testing.T) {
	for _, mode := range []Mode{Inline, Preview} {
		chain, open, download := newChain(t)
		download.err = jira.ErrTooLarge
		got, err := chain.Open(t.Context(), pngRef(), mode)

		if !errors.Is(err, ErrPreviewFailed) || !errors.Is(err, jira.ErrTooLarge) {
			t.Errorf("Open(%s) error = %v, want ErrPreviewFailed wrapping ErrTooLarge", mode, err)
		}

		if got != Browser || len(open.previewed) != 0 {
			t.Errorf("Open(%s) = %s, previewed %v", mode, got, open.previewed)
		}

		assertCacheEmpty(t, chain.Cache)
	}
}

func TestOpenBrowserFallbackFailure(t *testing.T) {
	chain, open, _ := newChain(t)
	open.previewErr = errors.New("start qlmanage: not found")
	open.browserErr = errors.New("open in browser: exit status 1")
	_, err := chain.Open(t.Context(), pngRef(), Preview)

	if !errors.Is(err, ErrPreviewFailed) || !errors.Is(err, open.browserErr) {
		t.Errorf("Open() error = %v, want both failures", err)
	}
}

func TestOpenCanceledSkipsBrowser(t *testing.T) {
	chain, open, _ := newChain(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := chain.Open(ctx, pngRef(), Preview)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Open() error = %v, want context.Canceled", err)
	}

	if len(open.browsed)+len(open.previewed) != 0 {
		t.Errorf("Open() browsed %v, previewed %v after cancel", open.browsed, open.previewed)
	}

	assertCacheEmpty(t, chain.Cache)
}

func TestCacheMissThenHit(t *testing.T) {
	cache := NewCache(t.TempDir())
	download := &fakeDownloader{data: imageBytes}
	first, err := cache.Fetch(t.Context(), "10001", "screen.png", download)

	if err != nil {
		t.Fatalf("Fetch() miss error = %v", err)
	}

	second, err := cache.Fetch(t.Context(), "10001", "screen.png", download)

	if err != nil {
		t.Fatalf("Fetch() hit error = %v", err)
	}

	if first != second || len(download.calls) != 1 {
		t.Errorf("Fetch() paths %s / %s, downloads %d, want one download", first, second, len(download.calls))
	}
}

func TestCacheEmptyFileIsMiss(t *testing.T) {
	cache := NewCache(t.TempDir())
	download := &fakeDownloader{data: imageBytes}
	path := cache.Path("10001", "screen.png")

	if err := cache.ensureDir(); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := cache.Fetch(t.Context(), "10001", "screen.png", download); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	if len(download.calls) != 1 {
		t.Errorf("Fetch() downloads = %d, want 1", len(download.calls))
	}

	assertFileContent(t, path, imageBytes)
}

func TestCachePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no unix permission bits")
	}

	stateDir := t.TempDir()

	if err := os.MkdirAll(filepath.Join(stateDir, "cache"), 0o755); err != nil {
		t.Fatal(err)
	}

	cache := NewCache(stateDir)
	path, err := cache.Fetch(t.Context(), "10001", "screen.png", &fakeDownloader{data: imageBytes})

	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	assertPerm(t, filepath.Join(stateDir, "cache"), 0o700)
	assertPerm(t, path, 0o600)
}

func TestCachePathSanitized(t *testing.T) {
	cache := NewCache("/state")
	tests := []struct {
		id   string
		name string
		want string
	}{
		{"10001", "screen.png", "10001-screen.png"},
		{"10001", "../x", "10001-__x"},
		{"10001", "a/b", "10001-a_b"},
		{"10001", "..", "10001-_"},
		{"10001", ".hidden", "10001-hidden"},
		{"10001", `a\b`, "10001-a_b"},
		{"10001", "new\nline", "10001-new_line"},
		{"10001", "", "10001-attachment"},
		{"../../etc", "passwd", "____etc-passwd"},
		{"10001", `a:b*c?d"e<f>g|h.png`, "10001-a_b_c_d_e_f_g_h.png"},
		{"10001", "report. . ", "10001-report"},
		{"10001", ". ", "10001-attachment"},
	}

	for _, tt := range tests {
		got := cache.Path(tt.id, tt.name)

		if filepath.Dir(got) != filepath.Join("/state", "cache") || filepath.Base(got) != tt.want {
			t.Errorf("Path(%q, %q) = %s, want %s inside the cache", tt.id, tt.name, got, tt.want)
		}
	}
}

type slowDownloader struct {
	data string
}

func (s slowDownloader) Download(ctx context.Context, _ string, dst io.Writer, _ int64) error {
	for _, chunk := range strings.SplitAfter(s.data, "-") {
		if _, err := io.WriteString(dst, chunk); err != nil {
			return err
		}

		time.Sleep(time.Millisecond)
	}

	return ctx.Err()
}

func TestCacheConcurrentFetchOfOneAttachment(t *testing.T) {
	cache := NewCache(t.TempDir())
	data := strings.Repeat("chunk-", 20)
	paths := make([]string, 8)
	errs := make([]error, len(paths))

	var wg sync.WaitGroup

	for i := range paths {
		wg.Go(func() {
			paths[i], errs[i] = cache.Fetch(t.Context(), "10001", "screen.png", slowDownloader{data: data})
		})
	}

	wg.Wait()

	for i, path := range paths {
		if errs[i] != nil {
			t.Fatalf("Fetch() #%d error = %v", i, errs[i])
		}

		assertFileContent(t, path, data)
	}

	temps, _ := filepath.Glob(filepath.Join(cache.dir, tempPattern))

	if len(temps) != 0 {
		t.Errorf("temp files left behind: %v", temps)
	}
}

func TestCachePathShortensLongNames(t *testing.T) {
	name := strings.Repeat("é", 200) + ".png"
	got := filepath.Base(NewCache("/state").Path("10001", name))

	if len(got) > 200 || !strings.HasSuffix(got, ".png") || !strings.HasPrefix(got, "10001-é") {
		t.Errorf("Path() base = %s (%d bytes), want a short name keeping .png", got, len(got))
	}

	if !strings.Contains(got, "é") || strings.ContainsRune(got, '�') {
		t.Errorf("Path() base = %s, want valid UTF-8 without replacement runes", got)
	}
}

func TestCleanupByMtime(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	cache := NewCache(t.TempDir())

	if err := cache.ensureDir(); err != nil {
		t.Fatal(err)
	}

	old := writeAged(t, cache, "old.png", now.Add(-8*24*time.Hour))
	fresh := writeAged(t, cache, "fresh.png", now.Add(-6*24*time.Hour))
	subdir := filepath.Join(cache.dir, "keep")

	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Chtimes(subdir, now.Add(-30*24*time.Hour), now.Add(-30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	if err := cache.Cleanup(now); err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	assertMissing(t, old)
	assertExists(t, fresh)
	assertExists(t, subdir)
}

func TestCleanupMissingDir(t *testing.T) {
	if err := NewCache(filepath.Join(t.TempDir(), "none")).Cleanup(time.Now()); err != nil {
		t.Errorf("Cleanup() error = %v, want nil for a missing cache", err)
	}
}

func writeAged(t *testing.T, cache Cache, name string, mtime time.Time) string {
	t.Helper()

	path := filepath.Join(cache.dir, name)

	if err := os.WriteFile(path, []byte(imageBytes), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}

	return path
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()

	data, err := os.ReadFile(path)

	if err != nil || string(data) != want {
		t.Errorf("file %s = %q, %v, want %q", filepath.Base(path), data, err, want)
	}
}

func assertCacheEmpty(t *testing.T, cache Cache) {
	t.Helper()

	entries, err := os.ReadDir(cache.dir)

	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Errorf("cache holds %d entries, want none", len(entries))
	}
}

func assertPerm(t *testing.T, path string, want os.FileMode) {
	t.Helper()

	info, err := os.Stat(path)

	if err != nil {
		t.Fatal(err)
	}

	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", filepath.Base(path), got, want)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("%s still exists, want removed", filepath.Base(path))
	}
}

func assertExists(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); err != nil {
		t.Errorf("%s missing: %v", filepath.Base(path), err)
	}
}
