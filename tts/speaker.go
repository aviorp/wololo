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

	mu     sync.Mutex
	last   time.Time
	jobs   chan job
	active sync.WaitGroup
	done   chan struct{}
	stop   context.CancelFunc
}

var _ Speaker = (*QueueSpeaker)(nil)

// NewQueueSpeaker starts the worker. It stops when ctx is cancelled or Close is called.
func NewQueueSpeaker(ctx context.Context, log *zap.SugaredLogger, synth Synthesizer, player Player, cooldown time.Duration, clock Clock) *QueueSpeaker {
	if clock == nil {
		clock = time.Now
	}
	s := &QueueSpeaker{
		log: log, synth: synth, player: player, cooldown: cooldown, clock: clock,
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
			s.active.Done()
		}
	}
}

func (s *QueueSpeaker) speakNow(ctx context.Context, j job) {
	audio, err := s.synth.Synthesize(ctx, j.text)
	if err != nil {
		s.log.Warnw("tts synthesis failed", "error", err)
		return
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

	s.active.Add(1)
	select {
	case s.jobs <- job{text: text}:
		return
	default:
	}
	// Slot is taken: drop the waiting callout and put the new one in its place.
	// Only Speak sends and it holds mu, so the send below cannot block.
	select {
	case <-s.jobs:
		s.active.Done()
		s.log.Debugw("waiting callout replaced")
	default:
	}
	s.jobs <- job{text: text}
}

func (s *QueueSpeaker) Wait(ctx context.Context) {
	idle := make(chan struct{})
	go func() {
		s.active.Wait()
		close(idle)
	}()
	select {
	case <-idle:
	case <-ctx.Done():
	}
}

func (s *QueueSpeaker) Close() {
	s.stop()
	<-s.done
}

// NoopSpeaker logs the sentence instead of speaking it.
type NoopSpeaker struct{ log *zap.SugaredLogger }

var _ Speaker = (*NoopSpeaker)(nil)

func NewNoopSpeaker(log *zap.SugaredLogger) *NoopSpeaker { return &NoopSpeaker{log: log} }

func (n *NoopSpeaker) Speak(text string, urgent bool) {
	n.log.Infow("callout (tts off)", "text", text, "urgent", urgent)
}
func (n *NoopSpeaker) Wait(context.Context) {}
func (n *NoopSpeaker) Close()               {}
