# Whisper agent instructions

## Up

Cross-repo Home for the whole `/mnt/knowledge` set:

- Charter: `/mnt/knowledge/home/00_System/AGENTS.md`
- Registry row: `/mnt/knowledge/home/00_System/gitea-index.md` — `reallife-spark` → `whisper`
- Pointer doc: `/mnt/knowledge/home/05_Knowledge/docs/whisper.md`
- Vault routing: `/mnt/knowledge/home/00_System/vault-map.md`

Start here for work in this unit. Whisper is the local voice layer for OpenCode: push-to-talk capture, local transcription, normalization through an OpenAI-compatible endpoint, and spoken responses.

The numbered spine is canonical and this unit uses the **minimal** tier:

- `00_System/`: steering, purpose, navigation and log.
- `01_Inbox/`, `02_Daily/`, `03_Sources/`, `04_Evergreen/`, `05_Knowledge/`, `06_Projects/`, `07_Archives/`.
- Canonical copies live in their numbered directories; the ten matching names at the repo root are relative symlinks. Keep them resolving.
- Full-tier extras (`01_Inbox/web/`, `05_Knowledge/docs/`, `docs/`, the Matt Pocock skills, the vendored skills tree, `.env.example` and `USER_MANUAL.md`) are intentionally absent.

## Agent skills

Gitea `reallife-spark/whisper` is the daily origin; GitHub is the archive/upstream mirror.
New issues live in Gitea; the legacy tickets #4–#16 remain in `reallife-spark/home`. Do not
invent local labels. Domain terms live in `05_Knowledge/GLOSSARY.md`; decisions live in
`05_Knowledge/adr/`.

## Cross-repo contracts

The [[voice-contract|Voice Contract]] and Display Target contract live in Home at
`/mnt/knowledge/home/05_Knowledge/docs/adr/0007-unified-voice-display-contract.md`; this
unit's voice contract is `05_Knowledge/voice-contract.md`.

## Checks

Run `./scripts/check.sh` before reporting done. It runs `go test` and `go vet` in
`06_Projects/voice-bridge`. The canonical full check is `bin/home verify whisper` from
`/mnt/knowledge/home`; the pre-push hook runs the fast check.

## Working rules

- Global OpenCode config lives in `$XDG_CONFIG_HOME/opencode` (`/mnt/knowledge/.config/opencode`). This unit carries no project config; the copy under `~/.config/opencode/` is inactive.
- Do not write secrets, API keys or model binaries here; use paths and environment-variable names only.
- Do not claim microphone or speaker validation without a device. Report pending checks honestly.
- Repo-specific docs, ADRs and plans stay in this unit; cross-repo decisions stay in Home.
- Do not commit or push unless explicitly requested.
