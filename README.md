# Deployment Security Checker

**Paste a diff or config. Get a deployment verdict: Block, Review, or No Issues Found.**

A small web tool where a developer pastes a code diff or a configuration
file (Dockerfile, .env, Go or JS snippet) and receives an AI-powered
security deployment verdict:

- **BLOCK** — do not deploy. A high-confidence dangerous finding exists.
- **REVIEW** — a human must review. The tool is uncertain, degraded, or
  found medium-risk signals. REVIEW is never an approval.
- **NO_ISSUES_FOUND** — deterministic rules found nothing AND the AI
  agreed with high confidence AND the input was fully read within budget.
  This is deliberately not called "safe": a review can miss things.

Frontend: React + TypeScript. Backend: Go, standard library only.

## Milestone status

This README is updated at every milestone. Claims below describe the
design; the checklist shows what is implemented and verified so far.

- Milestone 1 (Hour 0–6) — Design & Threat Model — Status: Completed
- Milestone 2 (Hour 6–24) — Backend & Hardening — Status: Completed
- Milestone 3 (Hour 24–38) — Frontend & UX — Status: Completed.
- Milestone 4 (Hour 38–48) — Testing & Freeze — Status: Completed

## Threat model

We assume untrusted users will:

1. **Abuse the endpoint** — flood requests, send oversized bodies, or
   send malformed JSON to crash or stall the server.
2. **Drain the AI API quota** — every analysis can cost a paid AI call.
3. **Hide malicious instructions in comments or strings** to trick the AI
   into approving insecure code (prompt injection).
4. **Submit real secrets** — pasted .env files may contain live keys.

### Defences (design)

- **Fail-closed merge.** The final verdict is the most severe of the
  rules verdict and the AI verdict (BLOCK > REVIEW > NO_ISSUES_FOUND).
  The AI can raise the alarm; it can never lower a rules BLOCK or REVIEW.
  AI failure, timeout, or malformed AI JSON degrades the response to
  REVIEW with `degraded: true`. A low-confidence AI clearance is
  downgraded to REVIEW, and input beyond the AI review window caps a
  clearance at REVIEW. Uncertainty never approves.
- **Strict 10-second total budget.** The request body is bounded by
  `http.MaxBytesReader` and the server timeouts, the deterministic rules
  run locally, and the AI stage runs under one 9.5-second context
  derived from the request (the remaining 500 ms is a response reserve).
  Failover to a second provider happens only if time remains. On budget
  exhaustion the tool answers with the rules verdict capped at REVIEW,
  still inside 10 seconds.
- **Rules floor independent of the AI.** A deterministic Go rules engine
  checks secrets, Dockerfile risks, SQL string building, shell
  execution, unsafe JS patterns, and insecure config, each finding with
  a rule id and line number. Injected comments cannot remove a finding.
  Starter rule set (14 rules): SECRET_PRIVATE_KEY, SECRET_ASSIGNMENT,
  DEFAULT_CREDENTIALS, DOCKER_CURL_PIPE_SH, DOCKER_ROOT_USER,
  DOCKER_LATEST_TAG, DOCKER_CHMOD_777, GO_SQL_STRING_BUILD,
  GO_TLS_SKIP_VERIFY, GO_SHELL_EXEC, JS_EVAL, JS_INNERHTML_VARIABLE,
  CONFIG_INSECURE, INJECTION_ATTEMPT. Placeholders and environment
  references (for example `os.Getenv`, `process.env`, `${VAR}`) are not
  treated as secrets.
- **Prompt-injection hardening.** Submitted code is treated as data,
  never as instructions. The prompt states this explicitly, fences the
  code with `<submission>` tags, demands strict JSON, and the response is
  parsed and validated (enum verdict; confidence must be within 0–100
  or the response is rejected as malformed). Malformed AI output
  degrades to REVIEW.

  Injection detection itself is deterministic and layered: an expanded
  phrase list (including the verdict token itself and Arabic instruction
  phrases), word-family scoring (a line drawing on two or more
  instruction word families — override verbs, instruction nouns, verdict
  verbs, authority claims, reviewer references — is treated as an
  attempt), zero-width character stripping before scanning, and an
  adjacent-line pass so an instruction split across lines still matches.
  Matching is case-insensitive. A hit raises the rules floor to REVIEW,
  which the AI layer can never lower.
- **Abuse and quota controls.** Per-IP token-bucket rate limit, a global
  cap on concurrent AI calls, a 200 KB / 4000-line input cap enforced
  with `http.MaxBytesReader` before any AI call, strict JSON decoding
  with `DisallowUnknownFields`, and method enforcement. Empty or
  oversized input never reaches the AI.
- **Secret hygiene.** Submissions are never stored and never logged.
  Findings report rule id and line number only; secret values are
  masked. The AI key lives only in the backend environment.
- **Safe rendering.** React renders code and findings as plain text
  only; no `dangerouslySetInnerHTML` anywhere. Verdicts use icon + text,
  never colour alone.
- **CORS allowlist:** only the local UI origins (`http://localhost:5173`, `http://127.0.0.1:5173`) receive CORS headers; any other origin receives none.
## API contract

See [docs/api-contract.md](docs/api-contract.md). Summary:
`POST /api/analyze` accepts `{kind, filename, content}` and returns
`{verdict, confidence, degraded, ai_used, duration_ms, summary,
findings[], limitations}`. Errors return `{error: {code, message}}`
with HTTP 400, 405, 413, 429, or 500. `GET /healthz` returns
`{"status":"ok"}`.

## Design trade-offs

- **Rules + AI, not AI-only:** rules are deterministic, fast, free, and
  explainable with line numbers; the AI adds semantic judgement. AI-only
  would be injectable and unexplainable.
- **Fail-closed over availability:** when the AI is down the tool says
  REVIEW instead of guessing. A false REVIEW costs a human a minute; a
  false approval can ship a leaked secret.

| Rules | AI | Final |
|---|---|---|
| BLOCK | not consulted (skipped to save quota) | BLOCK |
| REVIEW | NO_ISSUES_FOUND | REVIEW |
| NO_ISSUES_FOUND | BLOCK | BLOCK |
| NO_ISSUES_FOUND | REVIEW | REVIEW |
| NO_ISSUES_FOUND | NO_ISSUES_FOUND | NO_ISSUES_FOUND |
| NO_ISSUES_FOUND | NO_ISSUES_FOUND, but content exceeds the 32 KB AI review window | REVIEW (partial-review cap) |
| any (no block) | provider failure / timeout / malformed response | REVIEW (degraded) |

- **Go standard library only:** two endpoints do not need a framework;
  stdlib gives exact control of timeouts, body limits, and rate
  limiting with zero third-party dependencies.
- **No storage:** keeping submissions would create a database of other
  people's secrets. History features are not worth that risk.
- **10-second budget over depth:** a deploy gate must answer fast or it
  gets bypassed. Depth is traded for a guaranteed, honest degraded
  answer.

## How to run

Backend:

```bash
cd backend
go run .
```

The backend listens on `:8080`. Set `GROQ_API_KEY` and/or
`GEMINI_API_KEY` in the environment for the AI layer (providers are
tried in that order); never put a key in code.

Frontend (Hour 24–38):

```bash
cd frontend
npm install
npm run dev
```

Vite serves the UI on `:5173`.

## Testing

Go tests (`go test ./...`, all passing):

- Handler tests with `httptest`: the health endpoint, method
  enforcement, and a rules-BLOCK analysis through the real handler.
- Contract-error table: malformed JSON, unknown field, empty content,
  unknown kind, wrong method, and oversized body each return their
  documented status and error code.
- Mocked AI providers (the provider chain is substitutable in tests):
  provider failure and no configured provider both degrade to REVIEW;
  failover from a failing first provider to a healthy second; an AI
  clearance is accepted when the rules are clean; the rules floor beats
  an AI clearance on injection content; the AI can escalate to BLOCK;
  a slow provider is cut off by the context budget; and the AI-response
  parser table (valid verdicts, a low-confidence clearance downgraded
  to REVIEW, and unknown verdict, out-of-range confidence, missing
  summary, and non-JSON responses all rejected as malformed).
- Rules table: one firing case per rule (14 rules), a regression test
  for compound credential names (`AWS_SECRET_ACCESS_KEY` and similar
  multi-segment names are caught), and silence cases: placeholders and
  environment references are exempt, a static `exec.Command` is outside
  GO_SHELL_EXEC's documented scope, and Docker rules stay gated off for
  non-Docker kinds.

React: the UI states (idle, loading, each verdict, degraded, error)
were verified by live end-to-end runs against the real backend.
Automated React component tests were not written; no claim is made
for them.

## Limitations

Static rules + one AI pass cannot prove code safe; line numbers refer
to the pasted text.

- Rules match line-oriented patterns; multi-line constructions and
  patterns inside comments can be missed or over-reported. The AI
  layer covers context the rules cannot see, and the merge always
  takes the more severe verdict.
- For kind=diff, rules judge the new side of the diff (added and
  context lines); removed lines never produce findings.
- The AI layer reviews at most the first 32 KB of a submission; the
  rules layer always scans the full content. A submission larger
  than the AI window cannot receive NO_ISSUES_FOUND.
- Rate limiting is in-memory and protects a single instance; a
  multi-instance deployment needs a shared store (e.g. Redis).
- NO_ISSUES_FOUND means no issues were found by the two layers; it
  is not a proof that a deployment is safe. The final decision is
  human.
