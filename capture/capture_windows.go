//go:build windows

package capture

import (
	"context"
	"errors"
	"fmt"
	"image"

	"github.com/kbinani/screenshot"
)

const PRIMARY_DISPLAY = 0

type Screen struct{}

var _ Grabber = (*Screen)(nil)

func New() (*Screen, error) {
	if screenshot.NumActiveDisplays() < 1 {
		return nil, errors.New("no active display found")
	}
	return &Screen{}, nil
}

func (s *Screen) Grab(ctx context.Context) (image.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	img, err := screenshot.CaptureRect(screenshot.GetDisplayBounds(PRIMARY_DISPLAY))
	if err != nil {
		return nil, fmt.Errorf("capturing screen: %w", err)
	}
	return img, nil
}
