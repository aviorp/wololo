package capture

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func solid(w, h int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestPrepareResize(t *testing.T) {
	tests := []struct {
		name         string
		w, h         int
		wantW, wantH int
		fill         color.Color
		wantBlack    bool
	}{
		{"downscale 1080p", 1920, 1080, 1280, 720, color.RGBA{200, 120, 40, 255}, false},
		{"downscale 4k keeps aspect", 3840, 2160, 1280, 720, color.RGBA{200, 120, 40, 255}, false},
		{"exact width untouched", 1280, 800, 1280, 800, color.RGBA{10, 200, 10, 255}, false},
		{"never upscale", 640, 360, 640, 360, color.RGBA{10, 200, 10, 255}, false},
		{"black frame flagged", 800, 600, 800, 600, color.RGBA{0, 0, 0, 255}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Prepare(solid(tt.w, tt.h, tt.fill))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(f.JPEG))
			if err != nil {
				t.Fatalf("not a jpeg: %v", err)
			}
			if cfg.Width != tt.wantW || cfg.Height != tt.wantH {
				t.Fatalf("size %dx%d want %dx%d", cfg.Width, cfg.Height, tt.wantW, tt.wantH)
			}
			if f.Black != tt.wantBlack {
				t.Fatalf("black=%v want %v", f.Black, tt.wantBlack)
			}
		})
	}
}

func TestPrepareErrors(t *testing.T) {
	if _, err := Prepare(nil); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, err := Prepare(image.NewRGBA(image.Rect(0, 0, 0, 0))); err == nil {
		t.Fatal("expected error for empty image")
	}
}

func TestListImagesSorted(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"frame_000010.jpg", "frame_000002.png", "A.JPG", "notes.txt", "frame_000001.jpeg"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub.png"), 0o750); err != nil {
		t.Fatal(err)
	}
	got, err := ListImages(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range got {
		names = append(names, filepath.Base(p))
	}
	want := []string{"A.JPG", "frame_000001.jpeg", "frame_000002.png", "frame_000010.jpg"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("got %v want %v", names, want)
	}
	if _, err := ListImages(context.Background(), filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected error for missing dir")
	}
}

func TestPrepareFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, solid(2000, 1000, color.RGBA{50, 60, 70, 255})); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := PrepareFile(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := jpeg.DecodeConfig(bytes.NewReader(f.JPEG))
	if cfg.Width != 1280 || cfg.Height != 640 {
		t.Fatalf("size %dx%d", cfg.Width, cfg.Height)
	}
	if _, err := PrepareFile(context.Background(), filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("expected error")
	}
}

func TestPrepareFileRejectsHugeImage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "big.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 7681, 4321))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareFile(context.Background(), p); err == nil {
		t.Fatal("expected an error for an image above 8K")
	}
}

func TestFileFunctionsHonourCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := PrepareFile(ctx, "x.png"); err == nil {
		t.Fatal("PrepareFile ignored ctx")
	}
	if _, err := ListImages(ctx, "."); err == nil {
		t.Fatal("ListImages ignored ctx")
	}
}
