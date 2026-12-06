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

- [x] Hour 0–6: repository scaffold, threat model, strict API/JSON contract
- [ ] Hour 6–24: Go analysis engine, 10-second timeout/failover,
      prompt-injection and abuse protections, fail-closed merge
- [ ] Hour 24–38: React + TypeScript analyzer UI, error/degraded states,
      safe output rendering
- [ ] Hour 38–48: Go HTTP/AI mock unit tests, React component tests,
      adversarial cases, final cleanup, code freeze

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
  AI failure, timeout, malformed AI JSON, low confidence, or truncated
  input all degrade to REVIEW with `degraded: true`. Uncertainty never
  approves.
- **Strict 10-second total budget.** One context deadline covers the
  whole request: body read, rules, and AI attempts. The AI gets the
  remaining time minus a reserve; failover to a second model happens
  only if time remains. On budget exhaustion the tool answers with the
  rules verdict capped at REVIEW, still inside 10 seconds.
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
  code with a per-request nonce delimiter, demands strict JSON, and the
  response is parsed and validated (enum verdict, confidence clamped
  0–100). Malformed AI output degrades to REVIEW.
- **Abuse and quota controls.** Per-IP token-bucket rate limit, a global
  cap on concurrent AI calls, a 200 KB / 4000-line input cap enforced
  with `http.MaxBytesReader` before any AI call, strict JSON decoding
  with `DisallowUnknownFields`, method and content-type checks, exact
  CORS allowlist, and security headers. Empty or oversized input never
  reaches the AI.
- **Secret hygiene.** Submissions are never stored and never logged.
  Findings report rule id and line number only; secret values are
  masked. The AI key lives only in the backend environment.
- **Safe rendering.** React renders code and findings as plain text
  only; no `dangerouslySetInnerHTML` anywhere. Verdicts use icon + text,
  never colour alone.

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

The backend listens on `:8080`. Set `GEMINI_API_KEY` in the environment
for the AI layer (Hour 6–24); never put a key in code.

Frontend (Hour 24–38):

```bash
cd frontend
npm install
npm run dev
```

Vite serves the UI on `:5173`.

## Testing (planned, Hour 38–48)

Go: handler tests with `httptest`, rules table tests, merge-logic tests,
and mocked AI servers for success, timeout, HTTP 500, malformed JSON,
and injection attempts — including the key case where a mocked AI says
NO_ISSUES_FOUND while rules found a secret, which must still return
BLOCK. React: component tests for idle, loading, each verdict,
degraded, and error states. Adversarial cases must never return
NO_ISSUES_FOUND. Results will be recorded here only after they are run.

## Limitations

Static rules + one AI pass cannot prove code safe; NO_ISSUES_FOUND means
"nothing was found", not "nothing exists". Line numbers refer to the
pasted text. Rate limiting is in-memory and per-instance.
