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

Successful response (200):

```json
{
  "verdict": "BLOCK",
     "confidence": 92,
  "degraded": false,
  "ai_used": true,
  "duration_ms": 1840,
  "summary": "A live-looking secret is present in the submitted configuration.",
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
  "limitations": "Static rules plus one AI pass cannot prove code safe."
    } 
```

- `verdict`: one of `BLOCK | REVIEW | NO_ISSUES_FOUND`.
- `confidence`: integer 0–100.
- `degraded`: true when the AI could not be used (timeout, failure, or
  malformed AI output). When `degraded` is true, the verdict is never
  NO_ISSUES_FOUND.
- `ai_used`: whether an AI verdict contributed to the merge.
- `duration_ms`: total handler time; the design budget is 10 seconds.
- `findings[].severity`: one of `block | review`.
- `findings[].line`: 1-based line number in the submitted content.
- Secret values never appear in responses; findings carry rule id and
  line number only.

Merge rule (fail-closed): the final verdict is the most severe of the
rules verdict and the AI verdict (BLOCK > REVIEW > NO_ISSUES_FOUND).
The AI can raise the verdict but never lower a rules result. AI
failure, timeout, malformed AI JSON, low confidence, or truncated
input degrades to REVIEW.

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

One 10-second context deadline covers body read, rules, and AI
attempts. The AI receives the remaining time minus a 500 ms response
reserve; failover to a second model happens only if time remains. On
budget exhaustion the backend answers with the rules verdict capped at
REVIEW, still inside 10 seconds.
