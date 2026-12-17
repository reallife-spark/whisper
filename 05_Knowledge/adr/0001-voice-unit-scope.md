# ADR 0001 — Voice unit scope expansion and minimal spine

Status: accepted (2026-11-26)

## Context

The original plan created a local-only vault from the Gemini conversation, captured and distilled the source, and implemented a bridge. The user later expanded the scope to include a GitHub remote and push, changes to the active global OpenCode config, audio package and model installation, a new minimal bootstrap tier in Home, early issue publication, and hands-free extensions including spoken permission control.

Home's bootstrap contract only described a full spine. Fitness hard-coded the full requirement set, so a lighter unit would otherwise have needed an exemption. The installed OpenCode CLI is v2.3.2, while Home's adaptation doc still described a V1 binary and there are two plausible global config paths.

## Decision

1. Whisper is a separate unit at `/mnt/knowledge/whisper` with the minimal spine tier: the eight numbered dirs, canonical steering files and ten root links, without `01_Inbox/web/`, `05_Knowledge/docs/`, `docs/`, the promoted or vendored skills, `.env.example` or `USER_MANUAL.md`.
2. Home's registry carries an optional `Spine` column (`full` default, `minimal` opt-in); fitness validates each row against its tier.
3. The active global config is `$XDG_CONFIG_HOME/opencode`, currently `/mnt/knowledge/.config/opencode`. Global settings go in `opencode.json`; TUI plugins, keybinds and CLI appearance go in the v2 `cli.json`. The `~/.config/opencode` copy is inactive.
4. The voice plugin, remote creation, audio installs and hands-free triggers are in scope, but each remains a separately verifiable ticket. Hardware-dependent claims are deferred until devices exist.
5. Issues are published in Home until the whisper tracker is configured.

## Consequences

- Whisper starts lighter than a template clone and does not need an exemption in fitness.
- A minimal unit has no local skills install; it records tracker and domain decisions in its own steering.
- Changing the active global config affects every OpenCode session on this machine, so each edit has a timestamped backup and documented rollback.
- Existing full-tier units keep their behaviour; the tier is chosen at creation.
- The expanded scope raises the risk of unverified claims about audio hardware, so each ticket states what was actually tested.

## Alternatives considered

- **Use the full spine with an exemption.** Rejected: it hides real structure drift behind a special case.
- **Put everything under an existing repo's `06_Projects/`.** Rejected: the user asked for a separate unit, and the voice layer spans repos.
- **Edit `~/.config/opencode/opencode.json` for the plugin.** Rejected: that path is inactive under the current `XDG_CONFIG_HOME`, and TUI plugins do not load from the server config.
