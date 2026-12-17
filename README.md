# Whisper

Local-first voice layer for OpenCode. This is a private repo with the minimal spine tier; its steering starts at `00_System/AGENTS.md`.

The unit explores three paths recorded in the source conversation: the TUI voice plugin, a Go or Python bridge over `opencode serve`, and local audio tooling. The plugin slice is installed in the active global CLI config; everything else is planned.

See `05_Knowledge/voice-plugin.md` for the live config, endpoint options and rollback steps, and `05_Knowledge/adr/0001-voice-unit-scope.md` for the scope decision. New issues belong in `reallife-spark/whisper`; the legacy plan issues remain in Home.
