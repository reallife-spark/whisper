## What changed

Describe the slice and link the whisper issue it closes.

## Verification

- [ ] `go test ./...` and `go vet ./...` in `06_Projects/voice-bridge/`
- [ ] `bin/home fitness` from `/mnt/knowledge/home` when docs or pointers changed
- [ ] `git diff --check` in whisper and Home
- [ ] Evidence recorded in `02_Daily/YYYY-MM-DD.md` and `00_System/log.md`

## Hardware claims

State clearly whether verification used stub binaries, stub servers or real audio devices. Do not claim device validation from stub tests.

## Safety

For trigger or permission changes, confirm flags stay off by default and approval remains explicit.
