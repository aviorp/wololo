package coach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"go.uber.org/zap"

	"github.com/aviorp/wololo/config"
	"github.com/aviorp/wololo/llm"
	"github.com/aviorp/wololo/state"
)

type Trigger string

const (
	TRIGGER_TIMER Trigger = "timer"
	TRIGGER_SCOUT Trigger = "scout_snap"
)

type Urgency string

const (
	URGENCY_LOW  Urgency = "low"
	URGENCY_HIGH Urgency = "high"
)

const (
	FRAME_MIME      = "image/jpeg"
	MAX_GUIDE_SIZE  = 200 << 10
	MAX_SPEAK_WORDS = 15
	FLOAT_THRESHOLD = 800
)

// Response is the model's structured answer.
type Response struct {
	StateUpdate state.Update `json:"state_update"`
	Speak       *string      `json:"speak"`
	Urgency     Urgency      `json:"urgency"`
	Reason      string       `json:"reason"`
}

// Result is what the caller needs after a frame was analyzed.
type Result struct {
	Speak   string
	Urgency Urgency
	Reason  string
}

type Coach struct {
	log    *zap.SugaredLogger
	client llm.Client
	system string
	state  *state.State
}

func LoadGuide(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading guide: %w", err)
	}
	if len(data) > MAX_GUIDE_SIZE {
		return "", fmt.Errorf("guide %s is larger than %d bytes", path, MAX_GUIDE_SIZE)
	}
	return string(data), nil
}

func New(client llm.Client, cfg config.Config, guide string, log *zap.SugaredLogger) *Coach {
	return &Coach{
		log:    log,
		client: client,
		system: BuildSystem(cfg.Civ, cfg.Enemy, cfg.Lang, guide),
		state:  state.New(),
	}
}

func (c *Coach) State() *state.State { return c.state }

// Analyze sends the state JSON and one new frame, applies the state update and returns the callout, if any.
func (c *Coach) Analyze(ctx context.Context, frame []byte, trigger Trigger) (Result, error) {
	stateJSON, err := c.state.JSON()
	if err != nil {
		return Result{}, fmt.Errorf("encoding state: %w", err)
	}
	raw, err := c.client.Generate(ctx, llm.Request{
		System:    c.system,
		Prompt:    BuildPrompt(stateJSON, trigger),
		Image:     frame,
		ImageMIME: FRAME_MIME,
		Schema:    ResponseSchema(),
	})
	if err != nil {
		return Result{}, err
	}
	resp, err := ParseResponse(raw)
	if err != nil {
		return Result{}, err
	}
	c.state.Merge(resp.StateUpdate)
	res := Result{Urgency: resp.Urgency, Reason: resp.Reason}
	if resp.Speak != nil {
		res.Speak = strings.TrimSpace(*resp.Speak)
	}
	if n := len(strings.Fields(res.Speak)); n > MAX_SPEAK_WORDS {
		c.log.Warnw("callout dropped: too long", "words", n, "max", MAX_SPEAK_WORDS, "text", res.Speak)
		res.Speak = ""
	}
	return res, nil
}

// RecordCallout stores a line that was actually played, so the model does not repeat it.
func (c *Coach) RecordCallout(text string) { c.state.AddCallout(text) }

// ParseResponse decodes and validates the model output. An empty `speak` counts as null.
func ParseResponse(raw string) (Response, error) {
	var r Response
	dec := json.NewDecoder(strings.NewReader(raw))
	if err := dec.Decode(&r); err != nil {
		return Response{}, fmt.Errorf("malformed model response: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Response{}, errors.New("model response has trailing data after the JSON value")
	}
	if r.Speak != nil && strings.TrimSpace(*r.Speak) == "" {
		r.Speak = nil
	}
	switch r.Urgency {
	case URGENCY_LOW, URGENCY_HIGH:
	case "":
		if r.Speak != nil {
			return Response{}, errors.New("model response has speak but no urgency")
		}
		r.Urgency = URGENCY_LOW
	default:
		return Response{}, fmt.Errorf("model response has invalid urgency %q", r.Urgency)
	}
	return r, nil
}

func ResponseSchema() *llm.Schema {
	str := &llm.Schema{Type: llm.TYPE_STRING}
	ages := []string{
		string(state.AGE_UNKNOWN), string(state.AGE_DARK), string(state.AGE_FEUDAL),
		string(state.AGE_CASTLE), string(state.AGE_IMPERIAL),
	}
	num := &llm.Schema{Type: llm.TYPE_INTEGER}
	return &llm.Schema{
		Type: llm.TYPE_OBJECT,
		Properties: map[string]*llm.Schema{
			"state_update": {
				Type: llm.TYPE_OBJECT,
				Properties: map[string]*llm.Schema{
					"game_clock": str,
					"my_age":     {Type: llm.TYPE_STRING, Enum: ages},
					"enemy_age":  {Type: llm.TYPE_STRING, Enum: ages},
					"my_resources": {
						Type: llm.TYPE_OBJECT,
						Properties: map[string]*llm.Schema{
							"food": num, "wood": num, "gold": num, "stone": num,
						},
						Required: []string{"food", "wood", "gold", "stone"},
					},
					"spotted_events": {Type: llm.TYPE_ARRAY, Items: str},
				},
			},
			"speak":   {Type: llm.TYPE_STRING, Nullable: true},
			"urgency": {Type: llm.TYPE_STRING, Enum: []string{string(URGENCY_LOW), string(URGENCY_HIGH)}},
			"reason":  str,
		},
		Required: []string{"state_update", "speak", "urgency", "reason"},
	}
}

func languageRule(lang string) string {
	if lang == config.LANG_HEBREW {
		return "Hebrew, natural spoken masculine Hebrew, no transliteration of game terms unless players say them in English"
	}
	return "English"
}

// BuildSystem builds the system instruction: rules plus the civ guide.
func BuildSystem(civ, enemy, lang, guide string) string {
	enemyLine := "unknown yet - infer it from what the frame shows and record it in spotted_events"
	if enemy != "" {
		enemyLine = enemy
	}
	var b strings.Builder
	b.WriteString("You are a real-time strategy coach for Age of Empires IV. You see one screenshot at a time plus a compact JSON of what you already know about the match.\n\n")
	fmt.Fprintf(&b, "My civilization: %s\nEnemy civilization: %s\n\n", civ, enemyLine)
	b.WriteString("Rules:\n")
	b.WriteString("1. Speak ONLY when something new and actionable happens: an enemy scouting read, a timing window from the guide, a severe macro float, or an idle / age-up reminder.\n")
	fmt.Fprintf(&b, "2. A severe macro float means more than %d unspent of one resource.\n", FLOAT_THRESHOLD)
	fmt.Fprintf(&b, "3. `speak` is exactly one short spoken sentence of at most %d words, in %s. Use null when nothing changed.\n", MAX_SPEAK_WORDS, languageRule(lang))
	b.WriteString("4. Never repeat or paraphrase anything in last_callouts or already in spotted_events.\n")
	b.WriteString("5. urgency is `high` only when waiting would cost the game (incoming attack, about to lose units, large float); otherwise `low`.\n")
	b.WriteString("6. state_update contains only what you can read from this frame: game_clock (mm:ss), my_age, enemy_age, my_resources (all four numbers), and new spotted_events (short facts, one per item). Leave a field out when unsure.\n")
	b.WriteString("7. `reason` is one short English sentence for the developer log. It is never spoken.\n")
	b.WriteString("8. Reply with JSON only, matching the schema.\n\n")
	b.WriteString("Civ guide (the plan to compare the match against):\n---\n")
	b.WriteString(guide)
	b.WriteString("\n---\n")
	return b.String()
}

// BuildPrompt builds the per-frame user text.
func BuildPrompt(stateJSON []byte, trigger Trigger) string {
	var b strings.Builder
	if trigger == TRIGGER_SCOUT {
		b.WriteString("Trigger: scout snap. The player pressed the hotkey because the scout just found the enemy. Read the enemy civ, composition and build from this frame.\n")
	} else {
		b.WriteString("Trigger: timer tick. Routine check of the match.\n")
	}
	b.WriteString("Current state JSON:\n")
	b.Write(stateJSON)
	b.WriteString("\n\nThe attached image is the newest frame.")
	return b.String()
}
