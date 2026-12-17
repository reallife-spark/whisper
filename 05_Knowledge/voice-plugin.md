# Voice plugin configuration

## Active files

The installed CLI is v2.3.2. `opencode debug paths` reports the global config directory as `/mnt/knowledge/.config/opencode` because `XDG_CONFIG_HOME=/mnt/knowledge/.config`. The file under `/home/raxxar/.config/opencode/` is an inactive decoy and must not be edited for global changes.

- Global settings: `/mnt/knowledge/.config/opencode/opencode.json` (models, providers, permissions).
- Global CLI/TUI settings: `/mnt/knowledge/.config/opencode/cli.json` (theme, diffs, session, keybinds, `plugins`).
- Home project config: `/mnt/knowledge/home/.opencode/opencode.jsonc` (skills, worktree, references).

The voice plugin is TUI-only, so it is configured in `cli.json`:

```json
{
  "plugins": [
    {
      "package": "@renjfk/opencode-voice",
      "options": {
        "endpoint": "http://192.168.178.21:11434/v1",
        "model": "llama3.2:latest"
      }
    }
  ]
}
```

No API key is written: the endpoint is the existing unauthenticated cluster Ollama service. The model was confirmed present by `/v1/models`. A short chat-completion probe timed out at eight seconds, so model responsiveness is not yet claimed.

## Push-to-talk keybind

The active `cli.json` also frees `ctrl+r` for the plugin's `/stt-record` binding:

```json
{
  "keybinds": {
    "session.rename": "none"
  }
}
```

The v2 CLI normalizes `session_rename` to `session.rename` on load; the live file shows the normalized key. The Home project config was not touched. Interactive TUI verification of the key was not performed here; the evidence is the parsed config plus `opencode plugin list`.

## Backup and rollback

Before the plugin change, the live file was copied to `/mnt/knowledge/.config/opencode/cli.json.bak-20261126-225848`; before the keybind change it was copied again to `/mnt/knowledge/.config/opencode/cli.json.bak-20261126-230610`. To roll back the keybind only, restore the second backup; to remove the plugin as well, restore the first. Then:

1. Stop the OpenCode TUI session.
2. Copy the backup over `/mnt/knowledge/.config/opencode/cli.json`.
3. Confirm `opencode plugin list` reports no plugins.
4. Restart the TUI; the prior theme, diffs and session settings are restored from the backup.

Installing the plugin also populated OpenCode's package cache; removing the config entry disables loading even if the cached package remains. To clear the cache, remove `~/.cache/opencode/packages/@renjfk/` and restart.

## Verification performed

- `opencode plugin add @renjfk/opencode-voice` reported installation into the active global `cli.json`.
- The edited JSON parses and `opencode plugin list` shows version 1.0.0 from `@renjfk/opencode-voice`.
- `curl http://192.168.178.21:11434/v1/models` lists `llama3.2:latest`.

Not verified here: real microphone capture, Piper playback, or the plugin's own keybind in a live TUI session. Those belong to later tickets.
