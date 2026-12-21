package coach

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/aviorp/wololo/config"
	"github.com/aviorp/wololo/llm"
	"github.com/aviorp/wololo/state"
)

type fakeLLM struct {
	reply string
	err   error
	last  llm.Request
	calls int
}

func (f *fakeLLM) Generate(_ context.Context, req llm.Request) (string, error) {
	f.calls++
	f.last = req
	return f.reply, f.err
}

func TestParseResponse(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
		check   func(t *testing.T, r Response)
	}{
		{
			name: "valid",
			raw:  `{"state_update":{"game_clock":"05:10","my_age":"feudal","my_resources":{"food":10,"wood":20,"gold":30,"stone":0},"spotted_events":["enemy archers"]},"speak":"Build spearmen now","urgency":"high","reason":"archers"}`,
			check: func(t *testing.T, r Response) {
				if r.Speak == nil || *r.Speak != "Build spearmen now" || r.Urgency != URGENCY_HIGH {
					t.Fatalf("unexpected: %+v", r)
				}
				if r.StateUpdate.MyAge != state.AGE_FEUDAL || r.StateUpdate.MyResources.Wood != 20 {
					t.Fatalf("update: %+v", r.StateUpdate)
				}
			},
		},
		{
			name: "speak null",
			raw:  `{"state_update":{},"speak":null,"urgency":"low","reason":"nothing"}`,
			check: func(t *testing.T, r Response) {
				if r.Speak != nil {
					t.Fatalf("speak should be nil: %v", *r.Speak)
				}
			},
		},
		{
			name: "blank speak becomes null",
			raw:  `{"state_update":{},"speak":"  ","urgency":"low","reason":""}`,
			check: func(t *testing.T, r Response) {
				if r.Speak != nil {
					t.Fatal("blank speak should be nil")
				}
			},
		},
		{
			name: "null speak without urgency defaults low",
			raw:  `{"state_update":{},"speak":null,"reason":""}`,
			check: func(t *testing.T, r Response) {
				if r.Urgency != URGENCY_LOW {
					t.Fatalf("urgency=%q", r.Urgency)
				}
			},
		},
		{name: "trailing data", raw: `{"state_update":{},"speak":null,"urgency":"low","reason":""} {"x":1}`, wantErr: true},
		{name: "trailing whitespace ok", raw: "{\"state_update\":{},\"speak\":null,\"urgency\":\"low\",\"reason\":\"\"}\n  "},
		{name: "malformed", raw: `{"speak": "x"`, wantErr: true},
		{name: "not json", raw: `I think you should build archers`, wantErr: true},
		{name: "bad urgency", raw: `{"state_update":{},"speak":"hi","urgency":"medium","reason":""}`, wantErr: true},
		{name: "speak without urgency", raw: `{"state_update":{},"speak":"hi","reason":""}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := ParseResponse(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
			if tt.check != nil && err == nil {
				tt.check(t, r)
			}
		})
	}
}

func TestBuildPrompt(t *testing.T) {
	stateJSON := []byte(`{"game_clock":"01:00"}`)
	tests := []struct {
		name    string
		trigger Trigger
		want    []string
		notWant []string
	}{
		{"timer", TRIGGER_TIMER, []string{"timer tick", `{"game_clock":"01:00"}`, "newest frame"}, []string{"scout snap"}},
		{"scout", TRIGGER_SCOUT, []string{"scout snap", `{"game_clock":"01:00"}`}, []string{"timer tick"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildPrompt(stateJSON, tt.trigger)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in %q", w, got)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(got, w) {
					t.Errorf("unexpected %q in %q", w, got)
				}
			}
		})
	}
}

func TestBuildSystem(t *testing.T) {
	tests := []struct {
		name  string
		enemy string
		lang  string
		want  []string
	}{
		{"hebrew unknown enemy", "", config.LANG_HEBREW, []string{"GUIDE-BODY", "Hebrew", "unknown yet", "800", "15 words", "last_callouts"}},
		{"english known enemy", "mongols", config.LANG_ENGLISH, []string{"GUIDE-BODY", "Enemy civilization: mongols", "in English"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := BuildSystem("english", tt.enemy, tt.lang, "GUIDE-BODY")
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q", w)
				}
			}
		})
	}
}

func TestAnalyze(t *testing.T) {
	cfg := config.Config{Civ: "english", Lang: config.LANG_ENGLISH}
	tests := []struct {
		name      string
		reply     string
		err       error
		wantErr   bool
		wantSpeak string
		wantClock string
	}{
		{
			name:      "speaks without recording the callout",
			reply:     `{"state_update":{"game_clock":"03:00","spotted_events":["enemy scout"]},"speak":"Wall your wood line","urgency":"low","reason":"r"}`,
			wantSpeak: "Wall your wood line",
			wantClock: "03:00",
		},
		{
			name:      "too many words is dropped but state still updates",
			reply:     `{"state_update":{"game_clock":"05:00"},"speak":"one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen","urgency":"low","reason":"r"}`,
			wantClock: "05:00",
		},
		{
			name:      "exactly max words is kept",
			reply:     `{"state_update":{"game_clock":"05:30"},"speak":"one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen","urgency":"low","reason":"r"}`,
			wantSpeak: "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen",
			wantClock: "05:30",
		},
		{
			name:      "null speak still updates state",
			reply:     `{"state_update":{"game_clock":"04:00"},"speak":null,"urgency":"low","reason":"r"}`,
			wantClock: "04:00",
		},
		{name: "malformed leaves state", reply: `nope`, wantErr: true, wantClock: "00:00"},
		{name: "llm error leaves state", err: errors.New("boom"), wantErr: true, wantClock: "00:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeLLM{reply: tt.reply, err: tt.err}
			c := New(f, cfg, "guide", zap.NewNop().Sugar())
			res, err := c.Analyze(context.Background(), []byte{1, 2, 3}, TRIGGER_SCOUT)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
			if res.Speak != tt.wantSpeak {
				t.Errorf("speak=%q want %q", res.Speak, tt.wantSpeak)
			}
			if c.State().GameClock != tt.wantClock {
				t.Errorf("clock=%q want %q", c.State().GameClock, tt.wantClock)
			}
			if len(c.State().LastCallouts) != 0 {
				t.Errorf("analyze must not record callouts: %v", c.State().LastCallouts)
			}
			if f.last.ImageMIME != FRAME_MIME || len(f.last.Image) != 3 || !strings.Contains(f.last.Prompt, "scout snap") || f.last.Schema == nil {
				t.Errorf("request not built correctly: %+v", f.last)
			}
		})
	}
}

func TestAnalyzeSendsPreviousState(t *testing.T) {
	f := &fakeLLM{reply: `{"state_update":{"game_clock":"07:07"},"speak":"Go","urgency":"low","reason":""}`}
	c := New(f, config.Config{Civ: "english", Lang: "en"}, "g", zap.NewNop().Sugar())
	if _, err := c.Analyze(context.Background(), []byte{1}, TRIGGER_TIMER); err != nil {
		t.Fatal(err)
	}
	c.RecordCallout("Go")
	if _, err := c.Analyze(context.Background(), []byte{1}, TRIGGER_TIMER); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.last.Prompt, "07:07") || !strings.Contains(f.last.Prompt, `"last_callouts":["Go"]`) {
		t.Fatalf("second prompt lacks rolling state: %s", f.last.Prompt)
	}
}
