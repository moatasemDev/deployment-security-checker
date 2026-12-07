import { useState } from "react";
import type { FormEvent } from "react";
import { analyze, ApiError } from "./api";
import type { AnalyzeResponse, Kind } from "./types";
import ResultPanel from "./ResultPanel";
import "./App.css";

type Phase = "idle" | "loading" | "done" | "error";

const KIND_OPTIONS: { value: Kind; label: string }[] = [
  { value: "auto", label: "Auto-detect" },
  { value: "dockerfile", label: "Dockerfile" },
  { value: "env", label: ".env file" },
  { value: "go", label: "Go code" },
  { value: "js", label: "JavaScript / TypeScript" },
  { value: "diff", label: "Diff / patch" },
  { value: "config", label: "Config (generic)" },
];

export default function App() {
  const [kind, setKind] = useState<Kind>("auto");
  const [filename, setFilename] = useState("");
  const [content, setContent] = useState("");
  const [phase, setPhase] = useState<Phase>("idle");
  const [result, setResult] = useState<AnalyzeResponse | null>(null);
  const [error, setError] = useState<ApiError | null>(null);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setPhase("loading");
    setResult(null);
    setError(null);
    try {
      const res = await analyze({ kind, filename, content });
      setResult(res);
      setPhase("done");
    } catch (err) {
      setError(err instanceof ApiError ? err : new ApiError(0, "unknown", "Unexpected error."));
      setPhase("error");
    }
  }

  return (
    <div className="app">
      <header>
        <h1>Deployment Security Checker</h1>
        <p>
          Paste a diff or a configuration file and get a deployment verdict:
          Block, Review, or No Issues Found. Submissions are analyzed in
          memory only and are never stored.
        </p>
      </header>

      <form onSubmit={onSubmit} className="analyze-form">
        <div className="form-row">
          <label>
            Kind
            <select value={kind} onChange={(e) => setKind(e.target.value as Kind)}>
              {KIND_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>{o.label}</option>
              ))}
            </select>
          </label>
          <label className="grow">
            Filename (optional, inference hint)
            <input
              type="text"
              value={filename}
              onChange={(e) => setFilename(e.target.value)}
              placeholder="Dockerfile"
              maxLength={120}
            />
          </label>
        </div>
        <label>
          Content
          <textarea
            value={content}
            onChange={(e) => setContent(e.target.value)}
            rows={14}
            placeholder={"FROM node:latest\nUSER root"}
            spellCheck={false}
          />
        </label>
        <button type="submit" disabled={phase === "loading" || content.trim() === ""}>
          {phase === "loading" ? "Analyzing…" : "Analyze"}
        </button>
      </form>

      {phase === "loading" && (
        <p className="status" role="status">Analyzing… The AI layer may take up to 10 seconds.</p>
      )}

      {phase === "error" && error && (
        <div className="error-box" role="alert">
          <strong>Request failed ({error.code})</strong>
          <p>{error.message}</p>
        </div>
      )}

      {phase === "done" && result && <ResultPanel response={result} />}
    </div>
  );
}