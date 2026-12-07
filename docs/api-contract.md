# API / JSON Contract — Deployment Security Checker

This contract is strict: unknown fields are rejected, enums are closed,
and every response shape below is exact. The Go types in
`backend/contract.go` mirror this document field by field.

## POST /api/analyze

Request:

```http
POST /api/analyze
Content-Type: application/json
```

```json
{
  "kind": "auto",
  "filename": "Dockerfile",
  "content": "FROM node:latest\n..."
}
```

- `kind`: one of `auto | dockerfile | env | go | js | diff | config`.
  Default `auto`; the backend infers the kind from filename and content.
- `filename`: optional, max 120 characters; used only as an inference hint.
- `content`: required, non-empty, max 200 KB and 4000 lines. Larger
  input is rejected with 413 before any AI call.
- Unknown fields are rejected (`DisallowUnknownFields`).

Successful response (200) — a rules-layer BLOCK, decided before any AI
call:

```json
{
  "verdict": "BLOCK",
  "confidence": 0,
  "degraded": false,
  "ai_used": false,
  "duration_ms": 12,
  "summary": "Blocking security findings detected by the rules engine.",
  "findings": [
    {
      "rule_id": "SECRET_ASSIGNMENT",
      "severity": "block",
      "line": 3,
      "title": "Hardcoded secret",
      "explanation": "A credential-like value is assigned directly in the file.",
      "fix": "Move the value to a secret manager or environment variable and rotate the exposed key."
    }
  ],
  "limitations": "AI was not consulted: a blocking rule already decides the verdict, and AI can never lower it."
}
```

- `verdict`: one of `BLOCK | REVIEW | NO_ISSUES_FOUND`.
- `confidence`: integer 0–100.
- `degraded`: true when the AI could not be used (timeout, failure,
  malformed AI output, or saturated AI capacity). When `degraded` is
  true, the verdict is never NO_ISSUES_FOUND.
- `ai_used`: whether an AI verdict contributed to the merge.
- `duration_ms`: total analysis time measured by the backend; the
  design budget is 10 seconds.
- `findings[].severity`: one of `block | review`.
- `findings[].line`: 1-based line number in the submitted content.
- Secret values never appear in responses; findings carry rule id and
  line number only.

Merge rule (fail-closed): the final verdict is the most severe of the
rules verdict and the AI verdict (BLOCK > REVIEW > NO_ISSUES_FOUND).
The AI can raise the verdict but never lower a rules result. AI
failure, timeout, or malformed AI JSON degrades the response
(`degraded: true`) with the verdict capped at REVIEW. An AI clearance
reported with low confidence is downgraded to REVIEW. Input beyond the
AI review window caps a clearance at REVIEW; it does not weaken a
BLOCK or a REVIEW.

## Errors

All errors use one shape:

```json
{ "error": { "code": "payload_too_large", "message": "Content exceeds the 200 KB limit." } }
```

- 400 `invalid_request` — malformed JSON, empty content, unknown kind.
- 405 `method_not_allowed` — wrong HTTP method.
- 413 `payload_too_large` — content over 200 KB or 4000 lines.
- 429 `rate_limited` — per-IP limit reached; includes `Retry-After`.
- 500 `internal_error` — generic message, no internal details leaked.

## GET /healthz

```http
GET /healthz
```

```json
{ "status": "ok" }
```

## Timing contract

The end-to-end budget is 10 seconds. The request body is bounded in
the handler (MaxBytesReader and the server timeouts), and the
deterministic rules run first, locally, with no network calls. The AI
stage then runs under a single 9.5-second context derived from the
request context; the remaining 500 ms is a response reserve. Within
that context, each provider attempt receives an equal share of the
time left after the reserve, and failover to the next provider happens
only while time remains. On budget exhaustion the backend answers with
the rules verdict capped at REVIEW, still inside the budget.

`confidence` is the AI layer's self-reported confidence in its own
verdict (0–100). It is not a probability that the final verdict is
correct. When the verdict is decided or floored by the rules layer,
confidence still reports the AI figure; in degraded responses and in
rules-only BLOCK responses it is 0.

Provider failure is never an HTTP error: if every AI provider fails,
times out, or returns a malformed response, the API returns 200 with
`degraded: true`, `ai_used: false`, and the verdict capped at REVIEW.
A verdict of NO_ISSUES_FOUND is only possible when both layers ran
and agreed clean.

For `kind: "auto"`, the backend infers the kind from the filename
first (.env, Dockerfile, .go, .js/.ts, .diff/.patch), then from
content fingerprints (a FROM line means dockerfile, a @@ hunk header
means diff). Anything unrecognized falls back to "config", the safe
generic treatment.

`findings` contains deterministic rule findings only — a rule id and
a line number, never the matched secret text. The AI layer never
emits findings; it explains its verdict in `summary`. A finding's
severity is the rule's own weight; the final verdict is the merged
decision of both layers and may be more severe than every finding
when the AI escalates.

For `kind: "diff"`, line numbers refer to the submitted diff text.
