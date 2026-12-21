package state

import (
	"encoding/json"
	"strings"
	"sync"
)

type Age string

const (
	AGE_UNKNOWN  Age = "unknown"
	AGE_DARK     Age = "dark"
	AGE_FEUDAL   Age = "feudal"
	AGE_CASTLE   Age = "castle"
	AGE_IMPERIAL Age = "imperial"
)

const (
	MAX_SPOTTED_EVENTS = 20
	MAX_LAST_CALLOUTS  = 5
	MAX_TEXT_LEN       = 200
)

func (a Age) Valid() bool {
	switch a {
	case AGE_UNKNOWN, AGE_DARK, AGE_FEUDAL, AGE_CASTLE, AGE_IMPERIAL:
		return true
	}
	return false
}

type Resources struct {
	Food  int `json:"food"`
	Wood  int `json:"wood"`
	Gold  int `json:"gold"`
	Stone int `json:"stone"`
}

// State is the only history sent to the model. Old frames are never resent.
type State struct {
	mu            sync.Mutex
	GameClock     string    `json:"game_clock"`
	MyAge         Age       `json:"my_age"`
	EnemyAge      Age       `json:"enemy_age"`
	MyResources   Resources `json:"my_resources"`
	SpottedEvents []string  `json:"spotted_events"`
	LastCallouts  []string  `json:"last_callouts"`
}

// Update is the model's partial change to the state. Empty fields mean "no change".
type Update struct {
	GameClock     string     `json:"game_clock"`
	MyAge         Age        `json:"my_age"`
	EnemyAge      Age        `json:"enemy_age"`
	MyResources   *Resources `json:"my_resources"`
	SpottedEvents []string   `json:"spotted_events"`
}

func New() *State {
	return &State{
		GameClock:     "00:00",
		MyAge:         AGE_DARK,
		EnemyAge:      AGE_UNKNOWN,
		SpottedEvents: []string{},
		LastCallouts:  []string{},
	}
}

// Merge applies u. Unknown ages are ignored, new events are appended without duplicates and the list is capped.
func (s *State) Merge(u Update) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := strings.TrimSpace(u.GameClock); c != "" {
		s.GameClock = clip(c)
	}
	if u.MyAge != "" && u.MyAge.Valid() {
		s.MyAge = u.MyAge
	}
	if u.EnemyAge != "" && u.EnemyAge.Valid() {
		s.EnemyAge = u.EnemyAge
	}
	if u.MyResources != nil {
		s.MyResources = *u.MyResources
	}
	for _, e := range u.SpottedEvents {
		e = clip(strings.TrimSpace(e))
		if e == "" || contains(s.SpottedEvents, e) {
			continue
		}
		s.SpottedEvents = append(s.SpottedEvents, e)
	}
	s.SpottedEvents = tail(s.SpottedEvents, MAX_SPOTTED_EVENTS)
}

func (s *State) AddCallout(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	text = clip(strings.TrimSpace(text))
	if text == "" {
		return
	}
	s.LastCallouts = tail(append(s.LastCallouts, text), MAX_LAST_CALLOUTS)
}

func (s *State) JSON() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return json.Marshal(s)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func tail(list []string, n int) []string {
	if len(list) <= n {
		return list
	}
	return append([]string(nil), list[len(list)-n:]...)
}

func clip(s string) string {
	r := []rune(s)
	if len(r) <= MAX_TEXT_LEN {
		return s
	}
	return string(r[:MAX_TEXT_LEN])
}
