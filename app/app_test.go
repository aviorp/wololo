package app

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/aviorp/wololo/coach"
	"github.com/aviorp/wololo/config"
	"github.com/aviorp/wololo/llm"
	"github.com/aviorp/wololo/state"
)

type scriptedLLM struct {
	mu      sync.Mutex
	replies []string
	prompts []string
	calls   int
}

func (s *scriptedLLM) Generate(_ context.Context, req llm.Request) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prompts = append(s.prompts, req.Prompt)
	r := s.replies[s.calls]
	s.calls++
	return r, nil
}

type recordingSpeaker struct {
	spoken   []string
	onPlayed func(string)
}

func (r *recordingSpeaker) Speak(text string, _ bool) {
	r.spoken = append(r.spoken, text)
	r.onPlayed(text)
}
func (r *recordingSpeaker) Wait(context.Context) {}
func (r *recordingSpeaker) Close()               {}

func writePNG(t *testing.T, dir, name string) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.White)
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReplayProcessesFramesInOrderAndCarriesState(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b.png", "c.png", "a.png"} {
		writePNG(t, dir, n)
	}
	llmFake := &scriptedLLM{replies: []string{
		`{"state_update":{"game_clock":"01:00"},"speak":"First","urgency":"low","reason":""}`,
		`{"state_update":{"game_clock":"02:00","spotted_events":["enemy scout"]},"speak":null,"urgency":"low","reason":""}`,
		`{"state_update":{"game_clock":"03:00"},"speak":"Third","urgency":"high","reason":""}`,
	}}
	cfg := config.Config{Mode: config.MODE_REPLAY, Civ: "english", Lang: config.LANG_ENGLISH, Dir: dir}
	log := zap.NewNop().Sugar()
	co := coach.New(llmFake, cfg, "guide", log)
	sp := &recordingSpeaker{onPlayed: co.RecordCallout}
	a := newApp(cfg, log, co, sp)

	if err := a.Replay(context.Background()); err != nil {
		t.Fatal(err)
	}
	if llmFake.calls != 3 {
		t.Fatalf("calls=%d", llmFake.calls)
	}
	for i, want := range []string{`"game_clock":"00:00"`, `"game_clock":"01:00"`, `"game_clock":"02:00"`} {
		if !strings.Contains(llmFake.prompts[i], want) {
			t.Errorf("prompt %d lacks %s: %s", i, want, llmFake.prompts[i])
		}
	}
	if !strings.Contains(llmFake.prompts[1], `"last_callouts":["First"]`) {
		t.Errorf("played callout not carried: %s", llmFake.prompts[1])
	}
	if got := strings.Join(sp.spoken, ","); got != "First,Third" {
		t.Errorf("spoken=%s", got)
	}
	st := &state.State{}
	raw, err := co.State().JSON()
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, st); err != nil {
		t.Fatal(err)
	}
	if st.GameClock != "03:00" || len(st.SpottedEvents) != 1 || len(st.LastCallouts) != 2 {
		t.Errorf("final state: %s", raw)
	}
}

func TestCooldownFor(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		want int64
	}{
		{"replay uses default", config.Config{Mode: config.MODE_REPLAY}, int64(config.DEFAULT_COOLDOWN)},
		{"run uses flag", config.Config{Mode: config.MODE_RUN, Cooldown: 7}, 7},
	}
	for _, tt := range tests {
		if got := int64(cooldownFor(tt.cfg)); got != tt.want {
			t.Errorf("%s: got %d want %d", tt.name, got, tt.want)
		}
	}
}

func TestSaveFrameContinuesAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "frame_000007.jpg"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "frame_000008.jpg")); err != nil {
		t.Skip("symlinks unavailable")
	}
	a := &App{cfg: config.Config{SaveFrames: dir}, log: zap.NewNop().Sugar()}
	a.frameNo = highestFrame(dir)
	if a.frameNo != 8 {
		t.Fatalf("frameNo=%d", a.frameNo)
	}
	a.saveFrame([]byte("new"))
	a.saveFrame([]byte("new2"))
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("symlink target was written: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "frame_000007.jpg")); string(b) != "old" {
		t.Fatalf("existing frame overwritten")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "frame_000010.jpg")); err != nil || string(b) != "new2" {
		t.Fatalf("frame 10: %q %v", b, err)
	}
}
