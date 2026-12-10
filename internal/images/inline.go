package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"slices"

	"github.com/Ribas160/herdr-jira/internal/adf"
)

const (
	DefaultCellWidth  = 10
	DefaultCellHeight = 20
	maxDecodedBytes   = 128 << 20
)

var (
	ErrUnsupportedImage = errors.New("unsupported image format")
	ErrImageTooLarge    = errors.New("image too large")
	decodableFormats    = []string{"png", "jpeg", "gif"}
)

func Decode(r io.Reader) (image.Image, error) {
	data, err := readLimited(r)

	if err != nil {
		return nil, err
	}

	if err := checkConfig(data); err != nil {
		return nil, err
	}

	img, _, err := image.Decode(bytes.NewReader(data))

	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}

	return img, nil
}

func (c Cache) Decode(ctx context.Context, ref adf.ImageRef, downloader Downloader) (image.Image, error) {
	path, err := c.Fetch(ctx, ref.AttachmentID, ref.Name, downloader)

	if err != nil {
		return nil, err
	}

	file, err := os.Open(path)

	if err != nil {
		return nil, err
	}

	defer file.Close()

	return Decode(file)
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxDownload+1))

	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}

	if len(data) > MaxDownload {
		return nil, ErrImageTooLarge
	}

	return data, nil
}

func checkConfig(data []byte) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))

	if errors.Is(err, image.ErrFormat) || (err == nil && !slices.Contains(decodableFormats, format)) {
		return ErrUnsupportedImage
	}

	if err != nil {
		return fmt.Errorf("decode image header: %w", err)
	}

	if config.Width <= 0 || config.Height <= 0 || config.Width*config.Height*bytesPerPixel(config.ColorModel) > maxDecodedBytes {
		return ErrImageTooLarge
	}

	return nil
}

func bytesPerPixel(model color.Model) int {
	if _, ok := model.(color.Palette); ok {
		return 1
	}

	switch model {
	case color.GrayModel, color.AlphaModel:
		return 1
	case color.Gray16Model, color.Alpha16Model:
		return 2
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	}

	return 4
}

func Box(img image.Image, maxCols, maxRows, cellW, cellH int) (cols, rows int) {
	if img == nil {
		return 0, 0
	}

	if cellW <= 0 || cellH <= 0 {
		cellW, cellH = DefaultCellWidth, DefaultCellHeight
	}

	bounds := img.Bounds()
	pixelW, pixelH := float64(bounds.Dx()), float64(bounds.Dy())

	if pixelW <= 0 || pixelH <= 0 {
		return 0, 0
	}

	scale := min(1, limitScale(maxCols, cellW, pixelW), limitScale(maxRows, cellH, pixelH))
	cols = fitCells(pixelW*scale/float64(cellW), maxCols)
	rows = fitCells(pixelH*scale/float64(cellH), maxRows)

	return cols, rows
}

func limitScale(maxCells, cellSize int, pixels float64) float64 {
	if maxCells <= 0 {
		return 1
	}

	return float64(maxCells*cellSize) / pixels
}

func fitCells(cells float64, maxCells int) int {
	rounded := max(1, int(math.Round(cells)))

	if maxCells > 0 {
		return min(rounded, maxCells)
	}

	return rounded
}
