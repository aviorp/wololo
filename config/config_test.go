package config

import (
	"io"
	"testing"
	"time"
)

func TestValidateName(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		required bool
		wantErr  bool
	}{
		{"plain", "english", true, false},
		{"with space and dash", "holy-roman empire", true, false},
		{"empty required", "", true, true},
		{"empty optional", "", false, false},
		{"dotdot", "..", true, true},
		{"traversal", "../secrets", true, true},
		{"embedded dotdot", "a..b", true, true},
		{"slash", "a/b", true, true},
		{"backslash", `a\b`, true, true},
		{"drive colon", "c:evil", true, true},
		{"leading dot", ".hidden", true, true},
		{"null byte", "a\x00b", true, true},
		{"unicode", "אנגלים", true, true},
		{"too long", string(make([]byte, 100)), true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateName("civ", tt.in, tt.required)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateName(%q) err=%v wantErr=%v", tt.in, err, tt.wantErr)
			}
		})
	}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		args    []string
		wantErr bool
		check   func(t *testing.T, c Config)
	}{
		{
			name: "run defaults",
			key:  "k",
			args: []string{"run", "--civ", "english"},
			check: func(t *testing.T, c Config) {
				if c.Interval != 10*time.Second || c.Cooldown != 35*time.Second || c.Lang != "he" || c.Model != DEFAULT_MODEL || !c.TTS {
					t.Fatalf("unexpected defaults: %+v", c)
				}
			},
		},
		{
			name: "run no-tts",
			key:  "k",
			args: []string{"run", "--civ", "english", "--no-tts", "--lang", "en"},
			check: func(t *testing.T, c Config) {
				if c.TTS || c.Lang != "en" {
					t.Fatalf("unexpected: %+v", c)
				}
			},
		},
		{
			name: "replay defaults tts off",
			key:  "k",
			args: []string{"replay", "--dir", "x", "--civ", "english"},
			check: func(t *testing.T, c Config) {
				if c.TTS || c.Mode != MODE_REPLAY {
					t.Fatalf("unexpected: %+v", c)
				}
			},
		},
		{name: "traversal civ", key: "k", args: []string{"run", "--civ", "../x"}, wantErr: true},
		{name: "missing key", key: "", args: []string{"run", "--civ", "english"}, wantErr: true},
		{name: "bad lang", key: "k", args: []string{"run", "--civ", "english", "--lang", "fr"}, wantErr: true},
		{name: "tiny interval", key: "k", args: []string{"run", "--civ", "english", "--interval", "10ms"}, wantErr: true},
		{name: "replay without dir", key: "k", args: []string{"replay", "--civ", "english"}, wantErr: true},
		{name: "unknown command", key: "k", args: []string{"nope"}, wantErr: true},
		{name: "no command", key: "k", args: nil, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(ENV_API_KEY, tt.key)
			c, err := Parse(tt.args, io.Discard)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tt.wantErr)
			}
			if tt.check != nil && err == nil {
				tt.check(t, c)
			}
		})
	}
}
