# Whisper — glossary

- **TUI plugin** — a client-side OpenCode extension loaded from the v2 `cli.json`, not the server-side `opencode.json`.
- **Global config directory** — `$XDG_CONFIG_HOME/opencode`, currently `/mnt/knowledge/.config/opencode`.
- **Decoy config** — `/home/raxxar/.config/opencode/opencode.json`, inactive because `XDG_CONFIG_HOME` points elsewhere.
- **Push-to-talk** — a key that starts and stops recording; the plugin binds `ctrl+r`, which displaces session rename.
- **Normalization** — an LLM pass that turns raw transcript or markdown into natural spoken text through an OpenAI-compatible endpoint.
- **SSE bridge** — a service that watches `opencode serve` events and speaks when a session goes idle.
- **Piper worker** — an optional warm text-to-speech HTTP endpoint.
- **Minimal spine** — the eight numbered dirs, canonical steering files and root links, without the full bootstrap extras.
