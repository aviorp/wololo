# wololo

Real-time strategic coach for Age of Empires IV. Samples the screen, keeps a compact JSON match timeline, compares it with a civ guide and speaks short callouts.

## Hard rules

- Screenshot-only and read-only. Never read game memory, never inject into AoE4, never steal focus, never create a window.
- Pure Go. `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/wololo` must work from macOS. Do not add a cgo dependency.
- `GEMINI_API_KEY` comes from the environment (or `.env`). Never log it, never hardcode it.
- `go.uber.org/zap` only (sugared, key-value). No stdlib `log`, no `slog`.
- `ctx context.Context` is the first parameter of every I/O function.
- No `internal/` folder. Flat top-level packages.

## Layout

- `cmd/wololo/` entrypoint only.
- `app/` wiring, run loop, replay loop, shutdown.
- `config/` flags + env, validation.
- `capture/` screen grab (Windows only) and shared resize/JPEG encoding.
- `hotkey/` F8 on Windows, Enter on stdin elsewhere.
- `state/` rolling match state (bounded lists).
- `llm/` Gemini client behind an interface.
- `coach/` prompt building, response parsing, state update.
- `tts/` Edge TTS synth, oto playback, non-blocking replace-not-queue speaker.
- `guides/` civ guide markdown, one file per civ.

## Gates

`make test`, `make lint`, `make build-mac`, `make build-windows`.
Tests use stdlib `testing`, table-driven, no network.

## Edge TTS

The endpoint is unofficial. Version constants live only in `tts/edge_const.go`. When the service answers 403, compare them with `constants.py` of rany2/edge-tts.
