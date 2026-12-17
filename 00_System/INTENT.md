# Intent

Invariants:

1. Local-first: transcription and synthesis run on this machine or on the cluster endpoints already configured in Home; no new cloud dependency is introduced.
2. No secrets in this unit or in the global config: endpoints, model names and environment-variable names only.
3. Spoken approval is never implicit approval; permission requests need an explicit spoken yes.
4. Markdown and code are sanitized before synthesis.
5. The minimal spine stays minimal; full-tier extras are not reintroduced without a decision.
6. Validation claims match evidence: a stub HTTP/SSE server is not a microphone or speaker.
7. Home owns cross-repo tracking; this unit owns its own docs, ADRs and plans.
