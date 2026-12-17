# Tracker setup

Whisper uses Gitea Issues at `reallife-spark/whisper` for new work; GitHub is the archive/upstream mirror. The daily forge became canonical after the 2026-11-28 cutover. Legacy tickets #4–#16 stay in `reallife-spark/home`; new work belongs here.

## Labels

The Gitea tracker currently uses the confirmed `ready-for-agent` label for work an agent can start without clarification. Do not invent Home-specific `needs-triage`, `ready-for-human` or priority labels in this repo.

## Templates

- `.github/ISSUE_TEMPLATE/bug_report.md` — asks for reproduction steps and stub-versus-device evidence.
- `.github/ISSUE_TEMPLATE/feature_request.md` — asks for the smallest verifiable slice and acceptance checks.
- `.github/ISSUE_TEMPLATE/config.yml` — keeps blank issues enabled and points cross-repo work at Home.
- `.github/pull_request_template.md` — requires test, fitness, whitespace and hardware-claim checks.

The `.github/` files remain archive artifacts from the 2026-11-26 setup; daily filing uses `gitea-issue` and the label above.

## Entry points

- Spec: https://real-life.dev/gitea/reallife-spark/whisper/issues/1 (`ready-for-agent`).
- New bugs and features: `gitea-issue create reallife-spark/whisper --title "..." --body-file <path>`.
- Home cross-repo tickets: https://real-life.dev/gitea/reallife-spark/home/issues.
