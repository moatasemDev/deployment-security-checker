# Frontend — Deployment Security Checker

React + TypeScript UI for the Deployment Security Checker. A developer
pastes a code diff or a configuration file (Dockerfile, .env, Go or JS
snippet) and receives the backend's deployment verdict: BLOCK, REVIEW,
or NO_ISSUES_FOUND.

The backend must be running on `http://localhost:8080` (see the root
README). The browser talks to it cross-origin, and the backend allows
exactly this app's dev origin (`http://localhost:5173`).

## Run

```bash
npm install
npm run dev
```

Vite serves the UI on `:5173`. Production build: `npm run build`.

## Behaviour

- The form collects `kind` (default `auto`), an optional `filename`
  used only as an inference hint, and the pasted `content`, then posts
  to `POST /api/analyze` — the exact contract in `docs/api-contract.md`
  and `src/types.ts`.
- UI states: idle, loading (the AI layer may take up to 10 seconds),
  done (one of the three verdicts), degraded (shown with its own
  banner — a degraded REVIEW is never presented as a clearance), and
  error (the contract's error code and message, or `network_error`
  when the backend is unreachable).
- Safe rendering: every value returned by the backend is rendered as
  plain text through React. There is no `dangerouslySetInnerHTML`
  anywhere in this app.
- Submissions exist only in the page's memory; nothing is stored.
