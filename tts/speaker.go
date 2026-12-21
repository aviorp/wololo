package tts

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Speaker never blocks the caller. A new callout replaces one that is still waiting.
type Speaker interface {
	Speak(text string, urgent bool)
	// Wait blocks until nothing is queued or playing, or ctx ends.
	Wait(ctx context.Context)
	Close()
}

type Player interface {
	Play(ctx context.Context, mp3 []byte) error
}

type Clock func() time.Time

type job struct{ text string }

// QueueSpeaker is a one-slot speaker: one worker goroutine, a size-1 channel.
type QueueSpeaker struct {
	log      *zap.SugaredLogger
	synth    Synthesizer
	player   Player
	cooldown time.Duration
	clock    Clock

	onPlayed func(text string)

	mu      sync.Mutex
	last    time.Time
	jobs    chan job
	pending int
	idle    chan struct{} // open while pending > 0, closed when it reaches 0
	done    chan struct{}
	stop    context.CancelFunc
}

var _ Speaker = (*QueueSpeaker)(nil)

// NewQueueSpeaker starts the worker. It stops when ctx is cancelled or Close is called.
// onPlayed, if set, receives each line right before it is played.
func NewQueueSpeaker(ctx context.Context, log *zap.SugaredLogger, synth Synthesizer, player Player, cooldown time.Duration, clock Clock, onPlayed func(text string)) *QueueSpeaker {
	if clock == nil {
		clock = time.Now
	}
	s := &QueueSpeaker{
		log: log, synth: synth, player: player, cooldown: cooldown, clock: clock, onPlayed: onPlayed,
		jobs: make(chan job, 1),
		done: make(chan struct{}),
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		defer close(s.done)
		defer cancel()
		s.run(ctx)
	}()
	s.stop = cancel
	return s
}

func (s *QueueSpeaker) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case j := <-s.jobs:
			s.speakNow(ctx, j)
			s.mu.Lock()
			s.finish()
			s.mu.Unlock()
		}
	}
}

func (s *QueueSpeaker) speakNow(ctx context.Context, j job) {
	audio, err := s.synth.Synthesize(ctx, j.text)
	if err != nil {
		s.log.Warnw("tts synthesis failed", "error", err)
		return
	}
	if s.onPlayed != nil {
		s.onPlayed(j.text)
	}
	if err := s.player.Play(ctx, audio); err != nil {
		s.log.Warnw("tts playback failed", "error", err)
	}
}

// Speak queues text unless it is inside the cooldown and not urgent. Cooldown is checked before synthesis.
func (s *QueueSpeaker) Speak(text string, urgent bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.clock()
	if !urgent && !s.last.IsZero() && now.Sub(s.last) < s.cooldown {
		s.log.Debugw("callout dropped by cooldown", "text", text)
		return
	}
	s.last = now

	s.begin()
	select {
	case s.jobs <- job{text: text}:
		return
	default:
	}
	// Slot is taken: drop the waiting callout and put the new one in its place.
	// Only Speak sends and it holds mu, so the send below cannot block.
	select {
	case <-s.jobs:
		s.finish()
		s.log.Debugw("waiting callout replaced")
	default:
	}
	s.jobs <- job{text: text}
}

// begin and finish track queued or playing jobs. The caller holds mu.
func (s *QueueSpeaker) begin() {
	if s.pending == 0 {
		s.idle = make(chan struct{})
	}
	s.pending++
}

func (s *QueueSpeaker) finish() {
	s.pending--
	if s.pending == 0 {
		close(s.idle)
	}
}

func (s *QueueSpeaker) Wait(ctx context.Context) {
	s.mu.Lock()
	if s.pending == 0 {
		s.mu.Unlock()
		return
	}
	idle := s.idle
	s.mu.Unlock()
	select {
	case <-idle:
	case <-ctx.Done():
	case <-s.done:
	}
}

func (s *QueueSpeaker) Close() {
	s.stop()
	<-s.done
}

// NoopSpeaker logs the sentence instead of speaking it.
type NoopSpeaker struct {
	log      *zap.SugaredLogger
	onPlayed func(text string)
}

var _ Speaker = (*NoopSpeaker)(nil)

func NewNoopSpeaker(log *zap.SugaredLogger, onPlayed func(text string)) *NoopSpeaker {
	return &NoopSpeaker{log: log, onPlayed: onPlayed}
}

func (n *NoopSpeaker) Speak(text string, urgent bool) {
	n.log.Infow("callout (tts off)", "text", text, "urgent", urgent)
	if n.onPlayed != nil {
		n.onPlayed(text)
	}
}
func (n *NoopSpeaker) Wait(context.Context) {}
func (n *NoopSpeaker) Close()               {}
