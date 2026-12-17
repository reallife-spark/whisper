# Whisper — Index

## Start here

- [[00_System/AGENTS|Agent instructions]] — operating instructions for this unit.
- [[00_System/CONTEXT|Context]] — source provenance and current state.
- [[00_System/MISSION|Mission]], [[00_System/INTENT|Intent]] — purpose and invariants.
- [[05_Knowledge/MEMORY|Memory]], [[02_Daily/PLAN|Plan]], [[02_Daily/hot|Hot]] — standing state, active work order and snapshot.
- [[05_Knowledge/GLOSSARY|Glossary]] — voice and config vocabulary.
- [[README.md|Overview]] — repo summary.
- [[05_Knowledge/voice-plugin|Voice plugin]] — active global config, endpoint options, keybind and rollback.
- [[05_Knowledge/voice-architectures|Voice architectures]] — distilled three-architecture comparison from the source.
- [[05_Knowledge/voice-contract|Voice contract]] — cross-platform input and spoken-output contract.
- [[05_Knowledge/audio-stack|Audio stack]] — installed tools, model paths, verification output and hardware gap.
- [[05_Knowledge/tracker|Tracker setup]] — whisper issue labels, templates and entry points.
- [[05_Knowledge/adr/README|Architecture decision records]].
- [[03_Sources/gemini-voice-integration-2026-11-26|Source capture]] — verbatim source capture.
- [[06_Projects/whisper/spec|Work spec]] — work spec and parent issue URL.
- [[06_Projects/voice-bridge/README|Voice bridge]] — Go bridge over `opencode serve`, warm Piper worker, flag-gated hands-free triggers and stub-server tests.
- [[docs/agents/formal-verification|Formal verification]] — formal verification contract.

## Layout

- `00_System/` — steering, navigation and log.
- `01_Inbox/`, `03_Sources/`, `04_Evergreen/`, `06_Projects/`, `07_Archives/` — minimal-tier working dirs.
- `02_Daily/` — plan, snapshot and session records.
- `05_Knowledge/` — memory, glossary, config notes and ADRs.

Canonical copies live in the numbered dirs; root names are relative symlink aliases.
