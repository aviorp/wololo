package state

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestMerge(t *testing.T) {
	res := Resources{Food: 900, Wood: 120}
	tests := []struct {
		name  string
		start func() *State
		upd   Update
		check func(t *testing.T, s *State)
	}{
		{
			name:  "empty update changes nothing",
			start: New,
			upd:   Update{},
			check: func(t *testing.T, s *State) {
				if s.GameClock != "00:00" || s.MyAge != AGE_DARK || s.EnemyAge != AGE_UNKNOWN {
					t.Fatalf("unexpected: %+v", s)
				}
			},
		},
		{
			name:  "overwrites scalar fields",
			start: New,
			upd:   Update{GameClock: "04:30", MyAge: AGE_FEUDAL, EnemyAge: AGE_DARK, MyResources: &res},
			check: func(t *testing.T, s *State) {
				if s.GameClock != "04:30" || s.MyAge != AGE_FEUDAL || s.EnemyAge != AGE_DARK || s.MyResources.Food != 900 {
					t.Fatalf("unexpected: %+v", s)
				}
			},
		},
		{
			name:  "invalid age ignored",
			start: New,
			upd:   Update{MyAge: "stone-age"},
			check: func(t *testing.T, s *State) {
				if s.MyAge != AGE_DARK {
					t.Fatalf("age changed to %q", s.MyAge)
				}
			},
		},
		{
			name:  "events deduplicated",
			start: New,
			upd:   Update{SpottedEvents: []string{"enemy scout at 1:10", "enemy scout at 1:10", "  ", "archers"}},
			check: func(t *testing.T, s *State) {
				if len(s.SpottedEvents) != 2 {
					t.Fatalf("events: %v", s.SpottedEvents)
				}
			},
		},
		{
			name:  "events capped keeping newest",
			start: New,
			upd: func() Update {
				var ev []string
				for i := 0; i < MAX_SPOTTED_EVENTS+7; i++ {
					ev = append(ev, fmt.Sprintf("e%d", i))
				}
				return Update{SpottedEvents: ev}
			}(),
			check: func(t *testing.T, s *State) {
				if len(s.SpottedEvents) != MAX_SPOTTED_EVENTS {
					t.Fatalf("len=%d", len(s.SpottedEvents))
				}
				if s.SpottedEvents[len(s.SpottedEvents)-1] != fmt.Sprintf("e%d", MAX_SPOTTED_EVENTS+6) {
					t.Fatalf("newest dropped: %v", s.SpottedEvents)
				}
			},
		},
		{
			name:  "long text clipped",
			start: New,
			upd:   Update{SpottedEvents: []string{strings.Repeat("x", 1000)}},
			check: func(t *testing.T, s *State) {
				if len([]rune(s.SpottedEvents[0])) != MAX_TEXT_LEN {
					t.Fatalf("not clipped: %d", len(s.SpottedEvents[0]))
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.start()
			s.Merge(tt.upd)
			tt.check(t, s)
		})
	}
}

func TestAddCalloutCap(t *testing.T) {
	s := New()
	for i := 0; i < MAX_LAST_CALLOUTS+3; i++ {
		s.AddCallout(fmt.Sprintf("c%d", i))
	}
	s.AddCallout("   ")
	if len(s.LastCallouts) != MAX_LAST_CALLOUTS {
		t.Fatalf("len=%d", len(s.LastCallouts))
	}
	if s.LastCallouts[0] != "c3" {
		t.Fatalf("oldest not dropped: %v", s.LastCallouts)
	}
}

func TestJSONCompactAndFields(t *testing.T) {
	b, err := New().JSON()
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(string(b), "\n ") {
		t.Fatalf("not compact: %s", b)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"game_clock", "my_age", "enemy_age", "my_resources", "spotted_events", "last_callouts"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing %s in %s", k, b)
		}
	}
}
