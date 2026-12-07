import type { AnalyzeRequest, AnalyzeResponse, ApiErrorBody } from "./types";

const API_BASE = "http://localhost:8080";

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export async function analyze(req: AnalyzeRequest): Promise<AnalyzeResponse> {
  let res: Response;
  try {
    res = await fetch(`${API_BASE}/api/analyze`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    });
  } catch {
    throw new ApiError(0, "network_error", "Cannot reach the backend. Is it running on port 8080?");
  }
  if (!res.ok) {
    let code = "http_error";
    let message = `Request failed with status ${res.status}.`;
    try {
      const body = (await res.json()) as ApiErrorBody;
      if (body.error) {
        code = body.error.code;
        message = body.error.message;
      }
    } catch {
      // Body was not the contract error shape; keep the generic message.
    }
    throw new ApiError(res.status, code, message);
  }
  return (await res.json()) as AnalyzeResponse;
}