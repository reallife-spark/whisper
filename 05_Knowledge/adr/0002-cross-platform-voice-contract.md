# ADR 0002 — Cross-platform voice contract in the whisper bridge

Status: accepted (2026-11-27)

## Context

The unified voice work spans three repos: whisper owns the computer-side bridge and Piper worker, rls-ui owns the cockpit and browser adapters, and rls-mobile owns the phone client. Home ADR 0007 records the shared decision; the concrete input and output rules need an implementation-facing reference. Reusing names, event semantics and sanitizer rules across platforms prevents one surface from speaking on an aborted turn while another stays silent.

## Decision

1. `06_Projects/voice-bridge/speech.go` defines `SpeechInput`, the single-turn state machine with states `idle`, `listening` and `error`. It reuses `Capture` and `Transcribe`; it does not change Piper synthesis, `Speak`, `Sanitize`, SSE listening, wake word, hotkey or spoken approval.
2. Enter and hands-free triggers both call `Start`, then `Stop` or `Abort` on that instance. `Start` requires a permission probe; result events may be interim, and the final trimmed transcript is emitted once on `end`. `no-speech` and `aborted` are benign, `Abort` is a no-op unless this instance started listening, and `Close` removes temporary audio and closes the event stream.
3. `05_Knowledge/voice-contract.md` is the shared reference for event names, states, benign outcomes, sanitizer parity, provider preference and the explicit-send difference between the bridge and the browser/phone clients.
4. `06_Projects/voice-bridge/bridge.go` stages assistant text only while a turn is busy and speaks once on a genuine busy → idle transition. `session.error`, `session.aborted`, a retry status or text arriving outside an active turn marks the turn unspeakable, so stale or cancelled text cannot be synthesized on a later idle.
5. The Piper worker stays unauthenticated and loopback-only. Network exposure is a separate security decision, not a voice-contract feature.

## Consequences

- Stub-binary tests can cover permission denial, interim and final events, benign outcomes, abort-while-idle and cleanup without audio hardware.
- Browser and mobile adapters must match the same event semantics and single-emission rule; parity is a test obligation, not an assumption.
- The bridge's auto-send remains a whisper-specific choice documented in the contract; no other surface inherits it implicitly.
- No claim of real microphone, speaker or device validation follows from these tests.

## Alternatives considered

- **Let each repo define its own lifecycle.** Rejected: aborted and errored turns would diverge across surfaces.
- **Move the contract and implementation into Home.** Rejected: code and history stay in the owning repos; Home holds only the cross-repo decision.
- **Expose the Piper worker on the LAN for other surfaces.** Rejected: it has no authentication; browser and mobile clients degrade to platform speech instead.
