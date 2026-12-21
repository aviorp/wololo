package tts

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
	"github.com/hajimehoshi/go-mp3"
)

const (
	EDGE_SAMPLE_RATE = 24000
	POLL_INTERVAL    = 25 * time.Millisecond
)

// OtoPlayer plays MP3 in-process through oto. It never opens a window, so game focus is untouched.
type OtoPlayer struct {
	once sync.Once
	ctx  *oto.Context
	err  error
}

var _ Player = (*OtoPlayer)(nil)

func NewOtoPlayer() *OtoPlayer { return &OtoPlayer{} }

func (p *OtoPlayer) init() (*oto.Context, error) {
	p.once.Do(func() {
		c, ready, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate:   EDGE_SAMPLE_RATE,
			ChannelCount: 2,
			Format:       oto.FormatSignedInt16LE,
		})
		if err != nil {
			p.err = fmt.Errorf("opening audio device: %w", err)
			return
		}
		<-ready
		p.ctx = c
	})
	return p.ctx, p.err
}

func (p *OtoPlayer) Play(ctx context.Context, mp3Data []byte) error {
	octx, err := p.init()
	if err != nil {
		return err
	}
	dec, err := mp3.NewDecoder(bytes.NewReader(mp3Data))
	if err != nil {
		return fmt.Errorf("decoding mp3: %w", err)
	}
	if dec.SampleRate() != EDGE_SAMPLE_RATE {
		return fmt.Errorf("unexpected mp3 sample rate %d", dec.SampleRate())
	}
	pl := octx.NewPlayer(dec)
	pl.Play()
	for pl.IsPlaying() {
		select {
		case <-ctx.Done():
			pl.Pause()
			return ctx.Err()
		case <-time.After(POLL_INTERVAL):
		}
	}
	return nil
}
