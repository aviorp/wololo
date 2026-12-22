# wololo

<p align="center">
  <img src="https://media1.tenor.com/m/zVjUwQbNKFYAAAAd/age-of-empire-stuff.gif" alt="Wololo" width="360">
</p>

A real-time strategic coach for Age of Empires IV. It looks at your screen every few seconds (and on demand when you press a hotkey), keeps a small JSON timeline of the match, compares it with your civ guide and speaks one short callout into your headphones.

- Screenshot-only. It never reads game memory, never injects into the game, never opens a window and never takes focus.
- One Windows `.exe`, built with `CGO_ENABLED=0`. No runtime dependencies.
- Develop on macOS, play on Windows.

## Privacy

- Every sample is a screenshot of your **whole primary display**, not only the game. Chat, notifications and any other window on that screen are in the picture.
- Each screenshot, your guide text and the match state are sent to Google's Gemini API. How Google may use that data depends on your API plan, so check the Gemini API terms for your key.
- The text of each spoken callout is sent to Microsoft's Edge "read aloud" service. `--no-tts` turns this off.
- Screenshots are written to disk only when you pass `--save-frames`.

## Setup

1. Get a Gemini API key and put it in a `.env` file next to `wololo.exe` (or in the folder you run it from):
   ```
   GEMINI_API_KEY=your-key
   ```
   See `.env.example`. The key is read from the environment only and is never logged.
2. Put your guide in `guides/<civ>.md` (see `guides/english.md`). `--civ english` loads `guides/english.md`.
3. Build:
   ```
   make build-mac       # bin/wololo
   make build-windows   # bin/wololo.exe
   ```
   No `make` (for example on Windows, in PowerShell):
   ```
   go build -trimpath -o bin\wololo.exe .\cmd\wololo
   ```
   Or download a ready `wololo.exe` from the [releases page](https://github.com/aviorp/wololo/releases).
4. Copy `bin/wololo.exe` and the `guides/` folder to the Windows machine.

In AoE4 use **borderless fullscreen** (Options > Graphics > Display Mode). Exclusive fullscreen can give black frames to screen capture. wololo warns in the log when a frame is almost black.

**F8 is taken from the game while wololo runs.** It is registered as a global hotkey, so AoE4 will not receive F8.

## Commands

Live coaching (Windows only):

```
wololo run --civ english [--enemy mongols] [--interval 10s] [--cooldown 35s] \
           [--lang he] [--model gemini-3.8-flash] [--save-frames ./captures/game1] [--no-tts]
```

- Samples the primary display every `--interval`. Press **F8** when your scout finds the enemy for an immediate "scout snap".
- A timer tick is skipped while a model call is still running.
- `--cooldown` limits spoken callouts. A callout the model marks `high` urgency ignores it.
- `--lang` is `he` (masculine Hebrew, default) or `en`.
- `--save-frames` stores every frame sent to the model as `frame_000001.jpg`, ... so you can replay the match later.
- `--no-tts` only logs the callouts.
- On macOS/Linux `run` stops with "live capture is Windows only". Use `replay` there.

Offline replay (macOS or Windows):

```
wololo replay --dir ./captures/game1 --civ english [--enemy mongols] [--lang he] [--model gemini-3.8-flash] [--tts]
```

Runs the `.png`/`.jpg` files of the folder, sorted by name, through the same state and model pipeline. Use it to tune prompts and your guide without playing. TTS is off unless you pass `--tts`.

Stop either command with Ctrl+C.

## Notes

- Speech uses the Edge "read aloud" service (voices `he-IL-AvriNeural` and `en-US-GuyNeural`). It is an unofficial endpoint. If it starts answering HTTP 403, update the constants in `tts/edge_const.go` from `constants.py` of [rany2/edge-tts](https://github.com/rany2/edge-tts).
- Audio is played inside the process, so no media player window appears and game focus is never touched.
- Only the compact JSON state is carried between model calls. Old frames are never resent.

## Windows manual test checklist

- [ ] `wololo.exe run --civ english --no-tts --save-frames captures\t1` logs an analysis every interval and `captures\t1` fills with readable JPEGs (not black).
- [ ] Press F8 in game: a "scout_snap" analysis runs at once, the game keeps focus and does not pause or minimize.
- [ ] Close wololo, then press F8: the game sees the key again (hotkey was released).
- [ ] Run without `--no-tts`: a callout is heard in the headphones, no window appears, and the game stays in the foreground.
- [ ] Trigger two callouts quickly: the second replaces a waiting one, nothing piles up.
- [ ] Ctrl+C exits cleanly.
- [ ] `wololo.exe replay --dir captures\t1 --civ english --tts` works on the saved frames.
