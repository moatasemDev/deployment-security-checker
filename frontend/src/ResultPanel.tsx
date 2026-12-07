import type { AnalyzeResponse, Finding, Verdict } from "./types";

const VERDICT_META: Record<Verdict, { symbol: string; label: string; className: string }> = {
  BLOCK: { symbol: "✕", label: "BLOCK — do not deploy", className: "verdict verdict-block" },
  REVIEW: { symbol: "!", label: "REVIEW — a human must review", className: "verdict verdict-review" },
  NO_ISSUES_FOUND: { symbol: "✓", label: "NO ISSUES FOUND", className: "verdict verdict-ok" },
};

function FindingItem({ finding }: { finding: Finding }) {
  return (
    <li className="finding">
      <div className="finding-head">
        <code>{finding.rule_id}</code>
        <span className={`severity severity-${finding.severity}`}>{finding.severity}</span>
        <span className="finding-line">line {finding.line}</span>
      </div>
      <p className="finding-title">{finding.title}</p>
      <p>{finding.explanation}</p>
      <p className="finding-fix"><strong>Fix:</strong> {finding.fix}</p>
    </li>
  );
}

export default function ResultPanel({ response }: { response: AnalyzeResponse }) {
  const meta = VERDICT_META[response.verdict];
  return (
    <section className="result" aria-live="polite">
      <div className={meta.className}>
        <span className="verdict-symbol" aria-hidden="true">{meta.symbol}</span>
        <span>{meta.label}</span>
      </div>

      {response.degraded && (
        <p className="degraded-banner" role="alert">
          Degraded mode: the AI layer could not complete, so this verdict is capped at REVIEW and is not a clearance.
        </p>
      )}

      <p className="summary">{response.summary}</p>

      <dl className="meta-grid">
        <div><dt>AI used</dt><dd>{response.ai_used ? "yes" : "no"}</dd></div>
        <div><dt>AI confidence</dt><dd>{response.ai_used ? `${response.confidence}%` : "—"}</dd></div>
        <div><dt>Duration</dt><dd>{response.duration_ms} ms</dd></div>
      </dl>

      {response.findings.length > 0 ? (
        <ul className="findings">
          {response.findings.map((f, i) => (
            <FindingItem key={`${f.rule_id}-${f.line}-${i}`} finding={f} />
          ))}
        </ul>
      ) : (
        <p className="no-findings">No rule findings.</p>
      )}

      <p className="limitations"><strong>Limitations:</strong> {response.limitations}</p>
    </section>
  );
}