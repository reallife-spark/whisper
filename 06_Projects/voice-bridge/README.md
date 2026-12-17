# Voice bridge

Standalone Go bridge over `opencode serve`. It avoids the TUI plugin: press Enter to record, press again to stop, and the bridge transcribes locally, submits the prompt asynchronously and speaks the sanitized response when the session goes idle.

## Build and test

```bash
cd /mnt/knowledge/whisper/06_Projects/voice-bridge
go test ./...
go vet ./...
go build -o /tmp/voice-bridge .
go build -o /tmp/piper-worker ./cmd/piper-worker
```

The tests use stub binaries and `httptest` HTTP/SSE and synthesis servers; no microphone, speaker, Whisper model or Piper model is needed.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `OPENCODE_BASE_URL` | `http://127.0.0.1:4096` | `opencode serve` endpoint |
| `OPENCODE_SERVER_USERNAME` | `opencode` | Basic-auth user when a password is set |
| `OPENCODE_SERVER_PASSWORD` | empty | Basic-auth password |
| `WHISPER_BIN` | `whisper-cli` | local transcription binary |
| `WHISPER_MODEL` | `~/.local/share/whisper-cpp/ggml-large-v3-turbo-q5_0.bin` | ggml model |
| `PIPER_BIN` | `piper` | TTS binary |
| `PIPER_MODEL` | `~/.local/share/piper-voices/en_US-ryan-high.onnx` | voice model |
| `PIPER_URL` | empty (local Piper) | optional warm worker base URL, e.g. `http://127.0.0.1:8790` |
| `PLAYER_BIN` | `aplay` | raw PCM player; set to empty to disable playback |
| `VOICE_WAKE_WORD` | empty (off) | word that triggers a turn from locally transcribed audio |
| `VOICE_WAKE_DURATION` | `2s` | length of each wake-word capture slice |
| `VOICE_HOTKEY_DEVICE` | empty (off) | Linux evdev device, e.g. `/dev/input/event4` |
| `VOICE_HOTKEY_CODE` | `97` (`KEY_RIGHTCTRL`) | evdev key code that starts a turn |
| `VOICE_SPOKEN_APPROVAL` | `false` | enable spoken answers to `permission.asked` events |

## Speech input lifecycle

Each turn runs one `SpeechInput` state machine: `idle` → `listening` → `idle`, or `error` when a permission probe, capture or transcription fails. `Start` always probes permission before opening capture; a denial emits `error` and records nothing. While listening, the event stream exposes `start` and one interim `result` (offline capture has no partial recognition). `Stop` ends the turn and emits one final `end` with the trimmed transcript. `no-speech` and `aborted` are benign `end` events with an empty transcript and a reason, never failures. `Abort` is a no-op unless that instance started listening. `Close` aborts an active turn, removes the temporary wav file and closes the stream. Enter and every enabled hands-free trigger use the same Start/Stop/Abort path; the bridge still auto-sends a non-empty final transcript, while browser and mobile clients keep explicit send. The cross-repo contract is in `05_Knowledge/voice-contract.md`.

## Pocket ingest (audio → local text)

`cmd/pocket-ingest` (installed as `whisper-pocket`) makes a Pocket recorder a
voice-to-text source for the same local pipeline. It lists new recordings from
the Pocket Public API, fetches the pre-signed audio URL, downloads the MP3 and
runs `whisper-cli` over it. With `--translate` (default) whisper-cli converts
any source language to English; `--no-translate` keeps the source language.

```bash
go build -o ~/.local/bin/whisper-pocket ./cmd/pocket-ingest
whisper-pocket --out /tmp/turns.json            # new recordings only
whisper-pocket --all --limit 1 --keep-audio    # one recording, keep the MP3
```

Output is a JSON array with `pocket_id`, `title`, `recorded`, `duration`,
`language`, `pocket_transcript`, `pocket_summary`, `whisper_text`,
`whisper_translated` and `error`. The ingest never talks to the chat agent:
Home's `bin/pocket transcribe` stores the text in `02_Daily/pocket/` notes, and
the afk queue decides what becomes an issue.

| Variable | Default | Purpose |
|---|---|---|
| `POCKET_API_KEY` | from `/etc/aegis/secrets.env` | Pocket Public API key |
| `POCKET_API_BASE` | `https://public.heypocketai.com/api/v1/public` | API base |
| `WHISPER_BIN` | `~/.local/bin/whisper-cli` | transcription binary |
| `WHISPER_MODEL` | `~/.local/share/whisper-cpp/ggml-large-v3-turbo-q5_0.bin` | ggml model |
| `POCKET_CACHE` | `~/.cache/whisper-pocket` | audio cache and state |
| `POCKET_TRANSLATE` | `true` | `false` disables `--translate` |

The ingest marks a recording done only after transcription succeeds, so a
failed model run is retried on the next invocation. Transcripts that contain no
letters or digits (music/silence) are reported as empty. On raxxar's CPU,
large-v3-turbo q5 runs at roughly 7× realtime; Home schedules one recording per
day rather than blocking the sync timer.

## Warm Piper worker
The optional worker keeps Piper's model loaded between turns. Start it with `PIPER_ADDR` (default `127.0.0.1:8790`) plus the same `PIPER_BIN` and `PIPER_MODEL` values:

```bash
PIPER_ADDR=127.0.0.1:8790 /tmp/piper-worker
curl http://127.0.0.1:8790/healthz
curl -H 'Content-Type: application/json' \
  -d '{"text":"Hello **world**"}' \
  http://127.0.0.1:8790/synthesize -o speech.raw
```

### HTTP contract (for UI/SparkNet consumers)

| Endpoint | Method | Request | Success | Errors |
|---|---|---|---|---|
| `/healthz` | `GET` | none | `200 text/plain` `ok` | `405` non-GET |
| `/synthesize` | `POST` | JSON `{"text":"..."}`; body limit 1 MiB | `200 audio/raw`, raw PCM bytes | `400` invalid JSON/empty sanitized text, `405` non-POST, `500` synthesis failure |

- Sanitizes text with the same `speech.Sanitize` rules before Piper.
- Returns raw PCM from `piper --model <model> --output_raw`; consumers must know the model's sample rate/format.
- No authentication, no rate limiting; `ReadHeaderTimeout` 5s. Bind loopback by default.
- Bridge behavior: if `PIPER_URL` is set, try worker first; on any error/unavailability log and fall back to fresh local Piper. Worker is never required.

## Routes and events

- `POST /session` → `{"id": "..."}`.
- `POST /session/:id/prompt_async` → 204 on acceptance, with `parts: [{type: "text", text: "..."}]`.
- `GET /event` → SSE; `message.part.updated` carries assistant text, and `session.status` with `status.type: idle` triggers speech.

Verify the installed contract at `http://127.0.0.1:4096/doc`; the source conversation warns that `opencode attach --dir` can suppress status events.

## Hands-free and permissions

All triggers are off by default. Set `VOICE_WAKE_WORD` for an always-listening local loop that records short slices with `sox`, transcribes them with `whisper-cli` and starts a turn when the whole word is heard. Set `VOICE_HOTKEY_DEVICE` (and optionally `VOICE_HOTKEY_CODE`) to use a Linux evdev key or foot pedal without focusing the terminal. Enter still starts a turn in either mode.

Spoken permission control is separate: `VOICE_SPOKEN_APPROVAL=true` lets `permission.asked` events be announced, then a short locally transcribed answer is accepted. Only `approve`/`allow`/`yes` reply `once` and `deny`/`reject`/`no` reply `reject` to `POST /session/:id/permissions/:permissionID`. Unrecognised or failed answers leave the request pending; there is no implicit approval and never an automatic `always`. With the flag off, events are logged as pending and no reply is sent.

## Limits

Stub-server verification is not device validation. The live worker smoke test confirmed `200` and raw PCM output with the installed voice, but no speaker playback was attempted. Fenced code blocks are replaced with a spoken placeholder instead of being read aloud. Speech-input lifecycle, wake-word, hotkey and spoken-approval paths are verified with stub binaries and a stub SSE server; no real microphone, speaker or evdev device was exercised.
