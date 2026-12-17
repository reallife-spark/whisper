# Voice contract

This is the platform-neutral voice contract shared by the whisper bridge, the rls-ui cockpit and the rls-mobile client. Home records the cross-repo decision in its ADR 0007; each owning repo keeps the implementation. See `05_Knowledge/adr/0002-cross-platform-voice-contract.md` for why the contract lives here and how it is verified.

## Input lifecycle

Every surface implements one single-turn state machine with the states `idle`, `listening` and `error`:

1. An explicit trigger (Enter, hands-free trigger, browser button or phone control) calls `Start`. `Start` runs a permission probe first. A denial emits `error`, leaves no active capture and never produces a transcript.
2. Once listening, the surface emits `start` and interim `result` events. A surface with no streaming recogniser emits one empty interim `result`; it must not invent partial text.
3. `Stop` ends the turn and emits one final `end` with the trimmed transcript. The transcript is emitted exactly once per turn.
4. `no-speech` and `aborted` are benign: they end the turn with an empty transcript and a reason, never an `error` event.
5. `Abort` is a no-op unless that surface instance started listening. It discards the turn and emits no transcript.
6. Cleanup happens on `Close`, unmount or exit: stop capture, discard temporary audio and close the event stream.

Event vocabulary: `start`, `result` (interim or final), `end`, `error`. Transcript delivery is shared; prompt submission is not. The whisper bridge auto-sends a non-empty final transcript on stop, while the browser and mobile clients leave sending explicit.

## Spoken-output contract

All surfaces sanitize with the same rules: fenced code blocks become ` Code block omitted. `, markdown decoration (`*`, `#`, backticks and `_`) is stripped and the result is trimmed. Speech fires once on a genuine turn completion and never on an aborted or errored turn. Provider preference is Piper first, a fresh local Piper process on the computer, then platform speech synthesis in the browser and mobile clients.

## Piper worker HTTP contract

The optional warm worker lives in `06_Projects/voice-bridge/cmd/piper-worker`. It has **no authentication** and is intended for loopback/trusted-network use only (default `127.0.0.1:8790`, `PIPER_ADDR`).

| Endpoint | Method | Request | Success | Errors |
|---|---|---|---|---|
| `/healthz` | `GET` | none | `200 text/plain` body `ok` | `405` for non-GET |
| `/synthesize` | `POST` | JSON `{"text":"..."}` (`Content-Type: application/json`), body read up to 1 MiB | `200 audio/raw` with raw PCM bytes (`Content-Length` set) | `400` invalid JSON or empty sanitized text; `405` for non-POST; `500` synthesis failure |

Contract details:
- **Sanitization before synthesis**: worker applies the same `speech.Sanitize` rules before running Piper. Empty-after-sanitize text returns `400`.
- **Audio format**: raw PCM as produced by `piper --output_raw` for the configured voice model (consumer must know expected sample rate/format for that model; do not assume without config).
- **Bounds/timeouts**: request body limited to 1 MiB; worker uses request context for Piper command; server sets `ReadHeaderTimeout: 5s`. Clients should also apply their own timeout and max response size.
- **Failure handling**: consumers treat worker errors/unavailability as fallback signal (bridge falls back to local Piper process; browser/mobile fall back to platform speech). No hard conversation failure.
- **Security**: no auth, no rate limiting. Do not bind publicly. Any non-loopback exposure requires separate security decision.

## Network exposure

The optional Piper HTTP worker has no authentication. It accepts any `POST /synthesize` body and returns raw PCM. Bind it to loopback (the default `127.0.0.1:8790`); exposing it on a LAN or public interface requires a separate security decision with authentication and rate limits.

## Verification boundary

Input lifecycle, sanitizer parity and synthesis fallback are verified with stub binaries and local `httptest` servers; no real microphone or speaker is exercised, so these gates are not device validation.
