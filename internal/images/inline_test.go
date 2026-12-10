package images

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

const (
	pngGray = 0
	pngRGBA = 6
)

func openSample(t *testing.T, name string) *os.File {
	t.Helper()

	file, err := os.Open(filepath.Join("testdata", name))

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { file.Close() })

	return file
}

func TestDecodeFormats(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
	}{
		{name: "sample.png", width: 8, height: 4},
		{name: "sample.jpg", width: 6, height: 6},
		{name: "sample.gif", width: 4, height: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := Decode(openSample(t, tt.name))

			if err != nil {
				t.Fatalf("Decode() error = %v", err)
			}

			if got := img.Bounds().Size(); got != image.Pt(tt.width, tt.height) {
				t.Errorf("size = %v, want %dx%d", got, tt.width, tt.height)
			}
		})
	}
}

func TestCacheDecode(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "sample.png"))

	if err != nil {
		t.Fatal(err)
	}

	download := &fakeDownloader{data: string(data)}
	img, err := NewCache(t.TempDir()).Decode(context.Background(), pngRef(), download)

	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	if got := img.Bounds().Size(); got != image.Pt(8, 4) {
		t.Errorf("size = %v, want 8x4", got)
	}

	if len(download.calls) != 1 || download.calls[0] != pngRef().AttachmentID {
		t.Errorf("downloads = %v, want one of %s", download.calls, pngRef().AttachmentID)
	}
}

func TestDecodeGIFFirstFrame(t *testing.T) {
	img, err := Decode(openSample(t, "sample.gif"))

	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	r, g, b, _ := img.At(0, 0).RGBA()

	if r>>8 != 0xff || g>>8 != 0 || b>>8 != 0 {
		t.Errorf("pixel = %d,%d,%d, want red from the first frame", r>>8, g>>8, b>>8)
	}
}

func TestDecodeErrors(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		file    string
		wantErr error
	}{
		{name: "webp", file: "sample.webp", wantErr: ErrUnsupportedImage},
		{name: "text", data: []byte("plain text, not an image"), wantErr: ErrUnsupportedImage},
		{name: "empty", data: nil, wantErr: ErrUnsupportedImage},
		{name: "over the byte limit", data: bytes.Repeat([]byte{0}, MaxDownload+1), wantErr: ErrImageTooLarge},
		{name: "over the decoded size limit", data: pngHeader(t, 12_000, 12_000, 8, pngGray), wantErr: ErrImageTooLarge},
		{name: "16-bit colour over the decoded size limit", data: pngHeader(t, 4_100, 4_100, 16, pngRGBA), wantErr: ErrImageTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.data

			if tt.file != "" {
				data = readSample(t, tt.file)
			}

			img, err := Decode(bytes.NewReader(data))

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Decode() error = %v, want %v", err, tt.wantErr)
			}

			if img != nil {
				t.Errorf("Decode() image = %v, want nil", img.Bounds())
			}
		})
	}
}

func TestDecodeBudgetsBytesPerPixel(t *testing.T) {
	_, err := Decode(bytes.NewReader(pngHeader(t, 4_100, 4_100, 8, pngRGBA)))

	if err == nil || errors.Is(err, ErrImageTooLarge) {
		t.Errorf("Decode(8-bit 4100x4100) error = %v, want a decode error, not ErrImageTooLarge", err)
	}
}

func TestDecodeCorrupt(t *testing.T) {
	img, err := Decode(openSample(t, "corrupt.png"))

	if err == nil {
		t.Fatalf("Decode() image = %v, want an error", img.Bounds())
	}

	if errors.Is(err, ErrUnsupportedImage) {
		t.Errorf("Decode() error = %v, want a decode error, not ErrUnsupportedImage", err)
	}
}

func TestBox(t *testing.T) {
	tests := []struct {
		name             string
		width, height    int
		maxCols, maxRows int
		cellW, cellH     int
		wantCols         int
		wantRows         int
	}{
		{name: "natural size within limits", width: 200, height: 200, maxCols: 80, maxRows: 20, wantCols: 20, wantRows: 10},
		{name: "wide limited by columns", width: 2000, height: 200, maxCols: 80, maxRows: 20, wantCols: 80, wantRows: 4},
		{name: "tall limited by rows", width: 200, height: 2000, maxCols: 80, maxRows: 20, wantCols: 4, wantRows: 20},
		{name: "tiny keeps one cell", width: 3, height: 2, maxCols: 80, maxRows: 20, wantCols: 1, wantRows: 1},
		{name: "thin line keeps one row", width: 4000, height: 4, maxCols: 80, maxRows: 20, wantCols: 80, wantRows: 1},
		{name: "no row limit", width: 1000, height: 2000, maxCols: 50, maxRows: 0, wantCols: 50, wantRows: 50},
		{name: "no limits", width: 1000, height: 2000, wantCols: 100, wantRows: 100},
		{name: "terminal cell size", width: 160, height: 320, maxCols: 80, maxRows: 40, cellW: 8, cellH: 16, wantCols: 20, wantRows: 20},
		{name: "unknown cell size uses default", width: 100, height: 100, maxCols: 80, maxRows: 20, cellW: 0, cellH: 16, wantCols: 10, wantRows: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img := image.NewRGBA(image.Rect(0, 0, tt.width, tt.height))
			cols, rows := Box(img, tt.maxCols, tt.maxRows, tt.cellW, tt.cellH)

			if cols != tt.wantCols || rows != tt.wantRows {
				t.Errorf("Box() = %dx%d, want %dx%d", cols, rows, tt.wantCols, tt.wantRows)
			}

			if tt.maxCols > 0 && cols > tt.maxCols || tt.maxRows > 0 && rows > tt.maxRows {
				t.Errorf("Box() = %dx%d, exceeds %dx%d", cols, rows, tt.maxCols, tt.maxRows)
			}
		})
	}
}

func TestBoxEmpty(t *testing.T) {
	tests := []struct {
		name string
		img  image.Image
	}{
		{name: "nil", img: nil},
		{name: "zero size", img: image.NewRGBA(image.Rectangle{})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if cols, rows := Box(tt.img, 80, 20, 0, 0); cols != 0 || rows != 0 {
				t.Errorf("Box() = %dx%d, want 0x0", cols, rows)
			}
		})
	}
}

func readSample(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))

	if err != nil {
		t.Fatal(err)
	}

	return data
}

func pngHeader(t *testing.T, width, height int, depth, colorType byte) []byte {
	t.Helper()

	var buf bytes.Buffer

	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}

	data := buf.Bytes()[:33]
	binary.BigEndian.PutUint32(data[16:20], uint32(width))
	binary.BigEndian.PutUint32(data[20:24], uint32(height))
	data[24], data[25] = depth, colorType
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))

	return data
}
