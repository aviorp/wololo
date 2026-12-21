//go:build !windows

package capture

import (
	"context"
	"image"
)

type Screen struct{}

var _ Grabber = (*Screen)(nil)

func New() (*Screen, error) { return nil, ErrWindowsOnly }

func (s *Screen) Grab(context.Context) (image.Image, error) { return nil, ErrWindowsOnly }
