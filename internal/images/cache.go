package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	cacheDirName  = "cache"
	dirPerm       = 0o700
	MaxDownload   = 20 << 20
	MaxAge        = 7 * 24 * time.Hour
	maxNameBytes  = 160
	maxExtBytes   = 16
	fallbackName  = "attachment"
	tempPattern   = ".download-*"
	nameSeparator = "-"
	unsafeRunes   = `/\:*?"<>|`
)

type Downloader interface {
	Download(ctx context.Context, attachmentID string, dst io.Writer, limit int64) error
}

type Cache struct {
	dir string
}

var ErrNoCacheDir = errors.New("no directory for downloads")

func NewCache(stateDir string) Cache {
	if stateDir == "" {
		return Cache{}
	}

	return Cache{dir: filepath.Join(stateDir, cacheDirName)}
}

func (c Cache) Path(attachmentID, name string) string {
	return filepath.Join(c.dir, sanitize(attachmentID)+nameSeparator+sanitize(shorten(name)))
}

func (c Cache) Fetch(ctx context.Context, attachmentID, name string, downloader Downloader) (string, error) {
	if c.dir == "" {
		return "", ErrNoCacheDir
	}

	path := c.Path(attachmentID, name)

	if isCached(path) {
		return path, nil
	}

	if err := c.ensureDir(); err != nil {
		return "", err
	}

	if err := c.download(ctx, attachmentID, path, downloader); err != nil {
		return "", err
	}

	return path, nil
}

func (c Cache) Cleanup(now time.Time) error {
	if c.dir == "" {
		return nil
	}

	entries, err := os.ReadDir(c.dir)

	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read image cache: %w", err)
	}

	var errs []error

	for _, entry := range entries {
		errs = append(errs, c.removeExpired(entry, now))
	}

	return errors.Join(errs...)
}

func (c Cache) removeExpired(entry fs.DirEntry, now time.Time) error {
	if !entry.Type().IsRegular() {
		return nil
	}

	info, err := entry.Info()

	if err != nil || now.Sub(info.ModTime()) <= MaxAge {
		return nil
	}

	if err := os.Remove(filepath.Join(c.dir, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove cached image: %w", err)
	}

	return nil
}

func (c Cache) ensureDir() error {
	if err := os.MkdirAll(c.dir, dirPerm); err != nil {
		return fmt.Errorf("create image cache: %w", err)
	}

	if err := os.Chmod(c.dir, dirPerm); err != nil {
		return fmt.Errorf("secure image cache: %w", err)
	}

	return nil
}

func (c Cache) download(ctx context.Context, attachmentID, path string, downloader Downloader) error {
	file, err := os.CreateTemp(c.dir, tempPattern)

	if err != nil {
		return fmt.Errorf("create cached image: %w", err)
	}

	err = writeDownload(ctx, file, attachmentID, downloader)

	if err == nil {
		err = os.Rename(file.Name(), path)
	}

	if err != nil {
		_ = os.Remove(file.Name())
	}

	return err
}

func writeDownload(ctx context.Context, file *os.File, attachmentID string, downloader Downloader) error {
	downloadErr := downloader.Download(ctx, attachmentID, file, MaxDownload)
	closeErr := file.Close()

	if downloadErr != nil {
		return downloadErr
	}

	if closeErr != nil {
		return fmt.Errorf("write cached image: %w", closeErr)
	}

	return nil
}

func isCached(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func sanitize(name string) string {
	cleaned := strings.Map(func(r rune) rune {
		if strings.ContainsRune(unsafeRunes, r) || unicode.IsControl(r) {
			return '_'
		}

		return r
	}, name)
	cleaned = strings.ReplaceAll(cleaned, "..", "_")
	cleaned = strings.TrimRight(strings.TrimLeft(cleaned, "."), ". ")

	if cleaned == "" {
		return fallbackName
	}

	return cleaned
}

func shorten(name string) string {
	if len(name) <= maxNameBytes {
		return name
	}

	ext := filepath.Ext(name)

	if len(ext) > maxExtBytes {
		ext = ""
	}

	stem := strings.ToValidUTF8(name[:maxNameBytes-len(ext)], "")

	return stem + ext
}
