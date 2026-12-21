package tts

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
)

type fakeSynth struct {
	mu      sync.Mutex
	texts   []string
	gate    chan struct{} // when set, Synthesize blocks until it receives
	started chan string
}

func (f *fakeSynth) Synthesize(_ context.Context, text string) ([]byte, error) {
	if f.started != nil {
		f.started <- text
	}
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	f.texts = append(f.texts, text)
	f.mu.Unlock()
	return []byte(text), nil
}

func (f *fakeSynth) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

type fakePlayer struct {
	mu     sync.Mutex
	played []string
}

func (f *fakePlayer) Play(_ context.Context, mp3 []byte) error {
	f.mu.Lock()
	f.played = append(f.played, string(mp3))
	f.mu.Unlock()
	return nil
}

func (f *fakePlayer) got() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.played...)
}

func TestCooldownAndUrgency(t *testing.T) {
	type call struct {
		at     time.Duration
		text   string
		urgent bool
	}
	tests := []struct {
		name  string
		calls []call
		want  []string
	}{
		{
			name:  "first always spoken",
			calls: []call{{0, "a", false}},
			want:  []string{"a"},
		},
		{
			name:  "inside cooldown dropped",
			calls: []call{{0, "a", false}, {10 * time.Second, "b", false}},
			want:  []string{"a"},
		},
		{
			name:  "urgent bypasses cooldown",
			calls: []call{{0, "a", false}, {10 * time.Second, "b", true}},
			want:  []string{"a", "b"},
		},
		{
			name:  "after cooldown spoken",
			calls: []call{{0, "a", false}, {36 * time.Second, "b", false}},
			want:  []string{"a", "b"},
		},
		{
			name:  "urgent restarts the cooldown",
			calls: []call{{0, "a", false}, {10 * time.Second, "b", true}, {40 * time.Second, "c", false}, {46 * time.Second, "d", false}},
			want:  []string{"a", "b", "d"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			now := time.Unix(1_000_000, 0)
			base := now
			clock := func() time.Time { return now }
			synth, player := &fakeSynth{}, &fakePlayer{}
			s := NewQueueSpeaker(ctx, zap.NewNop().Sugar(), synth, player, 35*time.Second, clock)
			defer s.Close()

			for _, c := range tt.calls {
				now = base.Add(c.at)
				s.Speak(c.text, c.urgent)
				s.Wait(ctx) // keep ordering deterministic: finish before the next call
			}
			if got := synth.got(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("synth got %v want %v", got, tt.want)
			}
			if got := player.got(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("player got %v want %v", got, tt.want)
			}
		})
	}
}

func TestReplaceNotQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	synth := &fakeSynth{gate: make(chan struct{}), started: make(chan string, 8)}
	player := &fakePlayer{}
	s := NewQueueSpeaker(ctx, zap.NewNop().Sugar(), synth, player, 0, nil)
	defer s.Close()

	s.Speak("first", false)
	if got := <-synth.started; got != "first" {
		t.Fatalf("worker started %q", got)
	}
	// The worker is busy: these two compete for the single waiting slot.
	s.Speak("second", false)
	s.Speak("third", false)
	s.Speak("fourth", true)

	synth.gate <- struct{}{} // finish "first"
	if got := <-synth.started; got != "fourth" {
		t.Fatalf("expected only the newest callout to survive, worker started %q", got)
	}
	synth.gate <- struct{}{}
	s.Wait(ctx)

	want := []string{"first", "fourth"}
	if got := player.got(); !reflect.DeepEqual(got, want) {
		t.Fatalf("played %v want %v", got, want)
	}
}

func TestSpeakNeverBlocks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	synth := &fakeSynth{gate: make(chan struct{}), started: make(chan string, 1)}
	s := NewQueueSpeaker(ctx, zap.NewNop().Sugar(), synth, &fakePlayer{}, 0, nil)
	defer func() {
		cancel()
		close(synth.gate)
		s.Close()
	}()

	s.Speak("busy", false)
	<-synth.started
	done := make(chan struct{})
	go func() {
		for i := 0; i < 100; i++ {
			s.Speak("spam", true)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Speak blocked while the worker was busy")
	}
}
