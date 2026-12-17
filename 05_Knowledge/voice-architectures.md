# Voice architectures — distilled from the Gemini conversation

## Provenance

Source: `03_Sources/gemini-voice-integration-2026-11-26.md`, retrieved 2026-11-26. Original share `https://share.gemini.google/tRldST1q3e2y`; resolved share `https://share.gemini.google/jv6IXZnN0RXM`; final URL `https://gemini.google.com/share/31cf53b9bedad57d58fddae3ed0b8fa6`.

The source is a generated answer, not a vendor document. Everything below is a distillation of that answer and is **unverified** unless this unit records a separate check. The installed plugin's own README is the authority for its live config shape.

## 1. TUI plugin — `@renjfk/opencode-voice`

Runs in the OpenCode TUI on the machine that owns the audio hardware. It needs `sox`, `whisper-cli` from `whisper.cpp`, `piper`, and an OpenAI-compatible endpoint for normalization. The source separates capture/transcription/synthesis locally from the LLM cleanup step.

Generated setup commands (unverified):

```bash
sudo apt install -y sox libsox-fmt-pulse pulseaudio-utils build-essential cmake git curl
git clone https://github.com/ggerganov/whisper.cpp.git ~/src/whisper.cpp
cmake -B ~/src/whisper.cpp/build -S ~/src/whisper.cpp
cmake --build ~/src/whisper.cpp/build -j --config Release
python3 -m venv ~/.local/venvs/piper
~/.local/venvs/piper/bin/pip install piper-tts
```

Generated keybinds and commands (unverified): `ctrl+r` for `/stt-record`, `leader+r` for `/stt-submit`, `leader+s` for `/tts-speak`, `leader+v` for `/tts-mode`, `Escape` for `/tts-stop`, plus `/stt-mic` and `/stt-language`.

Caveats recorded in the source and in this unit:

- The answer gives conflicting config shapes: `plugins: [{package, options}]` and `plugin: [[package, options]]`. The installed v2 CLI uses the former in `cli.json`.
- It points at `~/.config/opencode/tui.json` or `opencode.json`. The active directory here is `$XDG_CONFIG_HOME/opencode`; the `~/.config/opencode` copy is inactive.
- Live config in this unit uses `keybinds.session.rename: none` (the CLI normalizes `session_rename` to that form).

## 2. SSH / headless patterns

**Pattern A — client-side attach.** Run the server on the headless host and attach a workstation TUI so the plugin uses local audio:

```bash
OPENCODE_SERVER_PASSWORD="..." opencode serve --hostname 127.0.0.1 --port 4096
ssh -N -L 4096:127.0.0.1:4096 user@headless-node &
opencode attach http://127.0.0.1:4096
```

The source warns that `opencode attach --dir` can suppress `session.status` SSE events in some builds and break auto-TTS. Unverified here.

**Pattern B — remote STT offloading.** Point the plugin at an OpenAI-compatible `/v1/audio/transcriptions` endpoint with `sttEndpoint` and `sttModel`; keep `sox` recording and Piper playback local.

**Pattern C — pure SSH.** Use OS-level dictation to type into the terminal, and forward raw PCM back with a TCP sink (the source uses `nc` and `aplay`). Unverified; `aplay` is not installed here.

## 3. Go / Python bridge over `opencode serve`

A standalone daemon avoids the TUI and gives control over triggers and speech.

API surface from the source (verify against `/doc` on the installed version):

- `POST /session` creates a session and returns its id.
- `POST /session/:id/prompt_async` submits a turn asynchronously with a 204 response.
- `GET /event` streams SSE; `message.part.updated` carries text deltas, `session.status` transitions to `idle` at turn end, and `permission.asked` signals a prompt.
- Basic auth from `OPENCODE_SERVER_USERNAME` / `OPENCODE_SERVER_PASSWORD` when set.

Generated flow (unverified): press a key → `sox -d -r 16000 -c 1 -b 16 /tmp/opencode_ptt.wav` → `whisper-cli -m MODEL -f wav --no-timestamps -nt` → `prompt_async` → wait for idle → strip fenced code blocks and markdown → pipe text into `piper --output_raw` and `aplay`.

Production extensions in the source: replace `Enter` with `evdev` or a hardware hotkey, keep Piper warm through `python3 -m piper.http_server` and `POST {"text": "..."}`, and speak `permission.asked` events before accepting spoken approve/deny through `POST /session/:id/permissions/:permissionID`. Spoken approval must remain explicit; this unit does not grant permission implicitly.

## Current unit position

Only architecture 1's config slice has been implemented. The bridge and Piper worker are planned tickets; none of the generated commands above have been executed against real audio hardware in this environment.
