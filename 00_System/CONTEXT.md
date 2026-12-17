# Context

Read `00_System/AGENTS.md` first, then `00_System/INTENT.md`, `05_Knowledge/MEMORY.md`, `02_Daily/PLAN.md` and `05_Knowledge/GLOSSARY.md`.

Whisper grew from the Gemini conversation "Voice Integration for OpenCode CLI": original share `https://share.gemini.google/tRldST1q3e2y`, resolved body `https://share.gemini.google/jv6IXZnN0RXM`, retrieved 2026-11-26. That conversation compares three paths: the TUI voice plugin, a Go or Python bridge over `opencode serve`, and local audio tooling.

Current state: private repo with the minimal spine and commits pushed to `reallife-spark/whisper`. The TUI plugin is installed in the active global CLI config with rollback documented. The Go bridge, warm Piper worker and flag-gated hands-free extensions are implemented with stub-server tests; the [[audio-stack|local audio stack]] is installed and verified offline with a TTS→STT round trip, but no capture or playback device is available here. Legacy tracking is in Home; new issues belong in the whisper tracker.

The source conversation contains conflicting config examples and warns that `opencode attach --dir` can suppress SSE status events. Treat generated instructions as unverified until they pass the unit's own checks.
