package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"github.com/aviorp/wololo/capture"
	"github.com/aviorp/wololo/coach"
	"github.com/aviorp/wololo/config"
	"github.com/aviorp/wololo/hotkey"
	"github.com/aviorp/wololo/llm"
	"github.com/aviorp/wololo/tts"
)

const (
	framePattern  = "frame_%06d.jpg"
	frameDirPerm  = 0o750
	frameFilePerm = 0o600
)

type App struct {
	cfg     config.Config
	log     *zap.SugaredLogger
	coach   *coach.Coach
	speaker tts.Speaker
	frameNo int
}

// New wires the app: guide, Gemini client, coach and speaker.
func New(ctx context.Context, cfg config.Config, log *zap.SugaredLogger) (*App, error) {
	guide, err := coach.LoadGuide(config.GuidePath(cfg.Civ))
	if err != nil {
		return nil, err
	}
	client, err := llm.NewGemini(ctx, cfg.APIKey, cfg.Model, llm.DEFAULT_TIMEOUT)
	if err != nil {
		return nil, err
	}

	var speaker tts.Speaker = tts.NewNoopSpeaker(log)
	if cfg.TTS {
		voice := tts.VOICE_ENGLISH
		if cfg.Lang == config.LANG_HEBREW {
			voice = tts.VOICE_HEBREW
		}
		cooldown := cfg.Cooldown // replay has no flag for it and the value is zero there
		speaker = tts.NewQueueSpeaker(ctx, log, tts.NewEdge(voice), tts.NewOtoPlayer(), cooldown, nil)
	}

	return &App{
		cfg:     cfg,
		log:     log,
		coach:   coach.New(client, cfg, guide),
		speaker: speaker,
	}, nil
}

func (a *App) Close() { a.speaker.Close() }

// Run samples the screen on a timer and on the scout hotkey until ctx is cancelled.
// The loop is single-threaded, so a tick that arrives during an LLM call is skipped.
func (a *App) Run(ctx context.Context) error {
	screen, err := capture.New()
	if err != nil {
		return err
	}
	if a.cfg.SaveFrames != "" {
		if err := os.MkdirAll(a.cfg.SaveFrames, frameDirPerm); err != nil {
			return fmt.Errorf("creating save-frames dir: %w", err)
		}
	}
	snaps, err := hotkey.Listen(ctx, a.log)
	if err != nil {
		return err
	}

	a.log.Infow("wololo running", "civ", a.cfg.Civ, "enemy", a.cfg.Enemy, "interval", a.cfg.Interval, "cooldown", a.cfg.Cooldown, "lang", a.cfg.Lang, "model", a.cfg.Model)
	ticker := time.NewTicker(a.cfg.Interval)
	defer ticker.Stop()

	for {
		var trigger coach.Trigger
		select {
		case <-ctx.Done():
			a.log.Infow("shutting down")
			return nil
		case <-ticker.C:
			trigger = coach.TRIGGER_TIMER
		case <-snaps:
			trigger = coach.TRIGGER_SCOUT
		}
		a.liveStep(ctx, screen, trigger)
		drain(ticker.C)
	}
}

func (a *App) liveStep(ctx context.Context, grabber capture.Grabber, trigger coach.Trigger) {
	img, err := grabber.Grab(ctx)
	if err != nil {
		if ctx.Err() == nil {
			a.log.Errorw("screen capture failed", "error", err)
		}
		return
	}
	frame, err := capture.Prepare(img)
	if err != nil {
		a.log.Errorw("preparing frame failed", "error", err)
		return
	}
	if frame.Black {
		a.log.Warnw("frame is almost all black: use borderless fullscreen in AoE4, not exclusive fullscreen")
	}
	a.saveFrame(frame.JPEG)
	a.analyze(ctx, frame.JPEG, trigger, "")
}

// Replay runs every image in dir, in name order, through the same coach pipeline.
func (a *App) Replay(ctx context.Context) error {
	files, err := capture.ListImages(a.cfg.Dir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no .png/.jpg files in %s", a.cfg.Dir)
	}
	a.log.Infow("replaying", "frames", len(files), "civ", a.cfg.Civ, "model", a.cfg.Model)
	for _, path := range files {
		if ctx.Err() != nil {
			return nil
		}
		frame, err := capture.PrepareFile(path)
		if err != nil {
			a.log.Errorw("skipping frame", "file", filepath.Base(path), "error", err)
			continue
		}
		a.analyze(ctx, frame.JPEG, coach.TRIGGER_TIMER, filepath.Base(path))
		a.speaker.Wait(ctx)
	}
	return nil
}

func (a *App) analyze(ctx context.Context, jpegBytes []byte, trigger coach.Trigger, file string) {
	res, err := a.coach.Analyze(ctx, jpegBytes, trigger)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			a.log.Errorw("analysis failed", "file", file, "error", err)
		}
		return
	}
	stateJSON, _ := a.coach.State().JSON()
	a.log.Infow("analyzed", "file", file, "trigger", trigger, "urgency", res.Urgency, "reason", res.Reason, "state", string(stateJSON))
	if res.Speak != "" {
		a.speaker.Speak(res.Speak, res.Urgency == coach.URGENCY_HIGH)
	}
}

func (a *App) saveFrame(jpegBytes []byte) {
	if a.cfg.SaveFrames == "" {
		return
	}
	a.frameNo++
	path := filepath.Join(a.cfg.SaveFrames, fmt.Sprintf(framePattern, a.frameNo))
	if err := os.WriteFile(path, jpegBytes, frameFilePerm); err != nil {
		a.log.Warnw("saving frame failed", "path", path, "error", err)
	}
}

func drain(ch <-chan time.Time) {
	select {
	case <-ch:
	default:
	}
}
