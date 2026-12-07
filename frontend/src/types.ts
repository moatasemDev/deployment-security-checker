export type Verdict = "BLOCK" | "REVIEW" | "NO_ISSUES_FOUND";
export type Severity = "block" | "review";
export type Kind =
  | "auto"
  | "dockerfile"
  | "env"
  | "go"
  | "js"
  | "diff"
  | "config";

export interface AnalyzeRequest {
  kind: Kind;
  filename: string;
  content: string;
}

export interface Finding {
  rule_id: string;
  severity: Severity;
  line: number;
  title: string;
  explanation: string;
  fix: string;
}

export interface AnalyzeResponse {
  verdict: Verdict;
  confidence: number;
  degraded: boolean;
  ai_used: boolean;
  duration_ms: number;
  summary: string;
  findings: Finding[];
  limitations: string;
}

export interface ApiErrorBody {
  error: { code: string; message: string };
}