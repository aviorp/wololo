package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Mode string

const (
	MODE_RUN    Mode = "run"
	MODE_REPLAY Mode = "replay"
)

const (
	LANG_HEBREW  = "he"
	LANG_ENGLISH = "en"
)

const (
	DEFAULT_MODEL    = "gemini-2.5-flash"
	DEFAULT_INTERVAL = 10 * time.Second
	DEFAULT_COOLDOWN = 35 * time.Second
	MIN_INTERVAL     = time.Second
	ENV_API_KEY      = "GEMINI_API_KEY"
	GUIDES_DIR       = "guides"
	MAX_NAME_LEN     = 64
)

type Config struct {
	Mode       Mode
	APIKey     string
	Civ        string
	Enemy      string
	Interval   time.Duration
	Cooldown   time.Duration
	Lang       string
	Model      string
	SaveFrames string
	NoTTS      bool
	Dir        string
	TTS        bool
}

// LoadDotEnv loads .env from the working directory, then from beside the executable.
// godotenv never overrides variables that are already set.
func LoadDotEnv() {
	_ = godotenv.Load()
	if exe, err := os.Executable(); err == nil {
		_ = godotenv.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}
}

// Parse reads the sub-command and its flags. Flag errors and -h are returned as errors.
func Parse(args []string, out io.Writer) (Config, error) {
	if len(args) == 0 {
		return Config{}, errors.New("missing command: use `run` or `replay`")
	}
	switch Mode(args[0]) {
	case MODE_RUN:
		return parseRun(args[1:], out)
	case MODE_REPLAY:
		return parseReplay(args[1:], out)
	default:
		return Config{}, fmt.Errorf("unknown command %q: use `run` or `replay`", args[0])
	}
}

func parseRun(args []string, out io.Writer) (Config, error) {
	cfg := Config{Mode: MODE_RUN}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&cfg.Civ, "civ", "", "civilization name (loads guides/<civ>.md)")
	fs.StringVar(&cfg.Enemy, "enemy", "", "enemy civilization, if already known")
	fs.DurationVar(&cfg.Interval, "interval", DEFAULT_INTERVAL, "time between screen samples")
	fs.DurationVar(&cfg.Cooldown, "cooldown", DEFAULT_COOLDOWN, "minimum time between spoken callouts (high urgency bypasses)")
	fs.StringVar(&cfg.Lang, "lang", LANG_HEBREW, "callout language: he or en")
	fs.StringVar(&cfg.Model, "model", DEFAULT_MODEL, "Gemini model")
	fs.StringVar(&cfg.SaveFrames, "save-frames", "", "directory to save every sent frame (usable with replay)")
	fs.BoolVar(&cfg.NoTTS, "no-tts", false, "log callouts instead of speaking them")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	cfg.TTS = !cfg.NoTTS
	cfg.APIKey = os.Getenv(ENV_API_KEY)
	return cfg, cfg.Validate()
}

func parseReplay(args []string, out io.Writer) (Config, error) {
	cfg := Config{Mode: MODE_REPLAY}
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&cfg.Dir, "dir", "", "directory with .png/.jpg screenshots, processed in name order")
	fs.StringVar(&cfg.Civ, "civ", "", "civilization name (loads guides/<civ>.md)")
	fs.StringVar(&cfg.Enemy, "enemy", "", "enemy civilization, if already known")
	fs.StringVar(&cfg.Lang, "lang", LANG_HEBREW, "callout language: he or en")
	fs.StringVar(&cfg.Model, "model", DEFAULT_MODEL, "Gemini model")
	fs.BoolVar(&cfg.TTS, "tts", false, "speak callouts")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	cfg.APIKey = os.Getenv(ENV_API_KEY)
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	if err := ValidateName("civ", c.Civ, true); err != nil {
		return err
	}
	if err := ValidateName("enemy", c.Enemy, false); err != nil {
		return err
	}
	if c.Lang != LANG_HEBREW && c.Lang != LANG_ENGLISH {
		return fmt.Errorf("lang must be %q or %q, got %q", LANG_HEBREW, LANG_ENGLISH, c.Lang)
	}
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("model must not be empty")
	}
	if c.Mode == MODE_RUN {
		if c.Interval < MIN_INTERVAL {
			return fmt.Errorf("interval must be at least %s", MIN_INTERVAL)
		}
		if c.Cooldown < 0 {
			return errors.New("cooldown must not be negative")
		}
	}
	if c.Mode == MODE_REPLAY && c.Dir == "" {
		return errors.New("replay needs --dir")
	}
	if c.APIKey == "" {
		return fmt.Errorf("%s is not set (put it in the environment or in a .env file)", ENV_API_KEY)
	}
	return nil
}

// ValidateName accepts a plain name: letters, digits, space, '-', '_' and '.' inside the name,
// with no path separators and no "..".
func ValidateName(field, name string, required bool) error {
	if name == "" {
		if required {
			return fmt.Errorf("%s is required", field)
		}
		return nil
	}
	if len(name) > MAX_NAME_LEN {
		return fmt.Errorf("%s is too long", field)
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\:`+"\x00") || strings.HasPrefix(name, ".") {
		return fmt.Errorf("%s must be a plain name, got %q", field, name)
	}
	for _, r := range name {
		ok := r == ' ' || r == '-' || r == '_' || r == '.' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return fmt.Errorf("%s has an invalid character %q", field, r)
		}
	}
	return nil
}

// GuidePath returns guides/<civ>.md from the working directory, falling back to the one beside the executable.
func GuidePath(civ string) string {
	name := strings.ToLower(civ) + ".md"
	local := filepath.Join(GUIDES_DIR, name)
	if _, err := os.Stat(local); err == nil {
		return local
	}
	if exe, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(exe), GUIDES_DIR, name)
		if _, err := os.Stat(beside); err == nil {
			return beside
		}
	}
	return local
}
