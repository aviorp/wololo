package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // register the PNG decoder for replay
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/image/draw"
)

const (
	MAX_WIDTH    = 1280
	JPEG_QUALITY = 75
	// BLACK_LUMA_MAX is the mean 8-bit luma under which a frame counts as black.
	BLACK_LUMA_MAX = 4
	SAMPLE_STRIDE  = 16
	// MAX_IMAGE_PIXELS rejects replay files above 8K (7680x4320).
	MAX_IMAGE_PIXELS = 7680 * 4320
)

// ErrWindowsOnly is returned by live capture on non-Windows builds.
var ErrWindowsOnly = errors.New("live capture is Windows only")

// Grabber captures the current screen.
type Grabber interface {
	Grab(ctx context.Context) (image.Image, error)
}

// Frame is a JPEG ready to send to the model.
type Frame struct {
	JPEG []byte
	// Black is true when the source was almost all black, the symptom of exclusive fullscreen.
	Black bool
}

// Prepare resizes to at most MAX_WIDTH (never upscales) and JPEG-encodes in memory.
func Prepare(img image.Image) (Frame, error) {
	if img == nil {
		return Frame{}, errors.New("nil image")
	}
	b := img.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return Frame{}, errors.New("empty image")
	}
	black := mostlyBlack(img)
	out := img
	if b.Dx() > MAX_WIDTH {
		h := b.Dy() * MAX_WIDTH / b.Dx()
		if h < 1 {
			h = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, MAX_WIDTH, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		out = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: JPEG_QUALITY}); err != nil {
		return Frame{}, fmt.Errorf("encoding jpeg: %w", err)
	}
	return Frame{JPEG: buf.Bytes(), Black: black}, nil
}

// PrepareFile decodes a .png/.jpg file and prepares it exactly like a live frame.
func PrepareFile(ctx context.Context, path string) (Frame, error) {
	if err := ctx.Err(); err != nil {
		return Frame{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return Frame{}, fmt.Errorf("opening image: %w", err)
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return Frame{}, fmt.Errorf("decoding %s: %w", filepath.Base(path), err)
	}
	if int64(cfg.Width)*int64(cfg.Height) > MAX_IMAGE_PIXELS {
		return Frame{}, fmt.Errorf("%s is %dx%d, larger than 8K", filepath.Base(path), cfg.Width, cfg.Height)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Frame{}, fmt.Errorf("rewinding image: %w", err)
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return Frame{}, fmt.Errorf("decoding %s: %w", filepath.Base(path), err)
	}
	return Prepare(img)
}

// ListImages returns the .png/.jpg/.jpeg files of dir sorted by name.
func ListImages(ctx context.Context, dir string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading frames directory: %w", err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".png", ".jpg", ".jpeg":
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func mostlyBlack(img image.Image) bool {
	b := img.Bounds()
	var sum, n uint64
	for y := b.Min.Y; y < b.Max.Y; y += SAMPLE_STRIDE {
		for x := b.Min.X; x < b.Max.X; x += SAMPLE_STRIDE {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += uint64((r + g + bl) / 3 >> 8)
			n++
		}
	}
	return n > 0 && sum/n < BLACK_LUMA_MAX
}
