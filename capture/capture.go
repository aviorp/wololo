package capture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // register the PNG decoder for replay
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/image/draw"
)

const (
	MaxWidth    = 1280
	JPEGQuality = 75
	// blackLumaMax is the mean 8-bit luma under which a frame counts as black.
	blackLumaMax = 4
	sampleStride = 16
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

// Prepare resizes to at most MaxWidth (never upscales) and JPEG-encodes in memory.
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
	if b.Dx() > MaxWidth {
		h := b.Dy() * MaxWidth / b.Dx()
		if h < 1 {
			h = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, MaxWidth, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		out = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: JPEGQuality}); err != nil {
		return Frame{}, fmt.Errorf("encoding jpeg: %w", err)
	}
	return Frame{JPEG: buf.Bytes(), Black: black}, nil
}

// PrepareFile decodes a .png/.jpg file and prepares it exactly like a live frame.
func PrepareFile(path string) (Frame, error) {
	f, err := os.Open(path)
	if err != nil {
		return Frame{}, fmt.Errorf("opening image: %w", err)
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		return Frame{}, fmt.Errorf("decoding %s: %w", filepath.Base(path), err)
	}
	return Prepare(img)
}

// ListImages returns the .png/.jpg/.jpeg files of dir sorted by name.
func ListImages(dir string) ([]string, error) {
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
	for y := b.Min.Y; y < b.Max.Y; y += sampleStride {
		for x := b.Min.X; x < b.Max.X; x += sampleStride {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += uint64((r + g + bl) / 3 >> 8)
			n++
		}
	}
	return n > 0 && sum/n < blackLumaMax
}
