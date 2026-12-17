# Whisper spec

Parent issue: https://real-life.dev/gitea/reallife-spark/whisper/issues/1 (`ready-for-agent`; GitHub remains archive/upstream). This file records the spec; the issue is the agent entry point. Do not close the issue as a substitute for finishing the work.

## Scope

The unit provides a local-first voice turn for OpenCode. The config, bootstrap, keybind, remote and source-capture slices are complete. Remaining work:

- Go [[06_Projects/voice-bridge/README|voice bridge]] over `opencode serve`: session creation, async prompt submission, SSE idle detection, speech sanitisation and stub-server verification.
- Optional Piper HTTP worker for warm synthesis.
- [[audio-stack|Local audio stack]]: system packages, `whisper-cli`, Piper and a voice model, with honest reporting when devices are absent.
- Hands-free extensions behind flags: wake-word or hardware hotkey trigger and explicit spoken permission approval.
- Shared `SpeechInput` state machine that routes Enter and hands-free triggers through one permission-probed Start/Stop/Abort path, with observable interim `result` and exactly one final trimmed `end`.
- Whisper [[tracker|tracker setup]] and final verification.

## Affected units

- `reallife-spark/whisper` owns code, this spec, ADRs, distilled notes and new issues.
- `reallife-spark/home` owns the registry row, glossary map, pointer doc and legacy tickets #4–#16.
- The active global OpenCode config is `/mnt/knowledge/.config/opencode/cli.json`; it already carries the plugin and the free `ctrl+r` keybind.

## Acceptance checks

- [x] Go bridge creates a session, submits an async prompt, listens on `/event`, speaks on `session.status: idle`, and sanitises markdown and code blocks.
- [x] Bridge and speech-input lifecycle verified against stub HTTP/SSE services and stub binaries only; no real microphone, speaker or evdev device was exercised, so this is not device validation.
- [x] Piper HTTP worker available, with the bridge still working without it.
- [x] Audio packages, `whisper-cli`, Piper and a voice model installed or blockers recorded; device validation pending where hardware is absent.
- [x] Wake-word, hotkey and spoken permission features flag-gated with no implicit approval.
- [x] `SpeechInput` emits permission denial as `error`, interim `result` while listening and the trimmed transcript once on `end`; `no-speech` and `aborted` stay benign, abort while idle is a no-op and `Close` cleans up.
- [x] Tracker configured from user answers; Home fitness, tests and both diff checks green.

## Provenance

Source capture: `03_Sources/gemini-voice-integration-2026-11-26.md`. Distillation: `05_Knowledge/voice-architectures.md`. Decision: `05_Knowledge/adr/0001-voice-unit-scope.md`. Generated commands in the source are unverified.
