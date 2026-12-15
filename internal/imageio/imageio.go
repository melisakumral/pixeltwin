// Package imageio decodes PNG, JPEG and GIF files with a pixel budget and
// reduces images to small luminance grids and thumbnails.
package imageio

import (
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // register the GIF decoder
	_ "image/jpeg" // register the JPEG decoder
	_ "image/png"  // register the PNG decoder
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Supported formats, as reported by image.DecodeConfig.
const (
	PNG  = "png"
	JPEG = "jpeg"
	GIF  = "gif"
)

// DefaultMaxPixels caps the decoded size of one image (about 100 megapixels)
// so a crafted header cannot make the decoder allocate gigabytes.
const DefaultMaxPixels = 100_000_000

var (
	// ErrUnsupported is returned for files that are not PNG, JPEG or GIF.
	ErrUnsupported = errors.New("unsupported image format")
	// ErrTooLarge is returned when an image exceeds the pixel budget.
	ErrTooLarge = errors.New("image exceeds the pixel budget")
)

// Info describes an image file without its pixels.
type Info struct {
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int64  `json:"bytes"`
}

// Pixels returns Width*Height.
func (i Info) Pixels() int { return i.Width * i.Height }

// IsImagePath reports whether the file name has a PNG, JPEG or GIF extension.
func IsImagePath(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".jpe", ".gif":
		return true
	}
	return false
}

// Decode opens and decodes the image at path. maxPixels <= 0 means
// DefaultMaxPixels.
func Decode(path string, maxPixels int) (image.Image, Info, error) {
	f, err := os.Open(path) // #nosec G304 -- paths come from the directory walk or the user
	if err != nil {
		return nil, Info{}, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, Info{}, err
	}
	return DecodeReader(f, fi.Size(), maxPixels)
}

// DecodeReader decodes an image from r, checking its header against the
// pixel budget before any pixel data is read.
func DecodeReader(r io.ReadSeeker, size int64, maxPixels int) (image.Image, Info, error) {
	if maxPixels <= 0 {
		maxPixels = DefaultMaxPixels
	}
	cfg, format, err := image.DecodeConfig(r)
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return nil, Info{}, ErrUnsupported
		}
		return nil, Info{}, err
	}
	switch format {
	case PNG, JPEG, GIF:
	default:
		return nil, Info{}, ErrUnsupported
	}
	info := Info{Format: format, Width: cfg.Width, Height: cfg.Height, Bytes: size}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, info, fmt.Errorf("empty image (%dx%d)", cfg.Width, cfg.Height)
	}
	if int64(cfg.Width)*int64(cfg.Height) > int64(maxPixels) {
		return nil, info, fmt.Errorf("%w: %dx%d", ErrTooLarge, cfg.Width, cfg.Height)
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, info, err
	}
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, info, err
	}
	return img, info, nil
}
