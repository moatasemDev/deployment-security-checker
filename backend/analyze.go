package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const maxContentBytes = 200 << 10
const maxContentLines = 4000
const maxFilenameLen = 120

var validKinds = map[string]bool{
	"auto": true, "dockerfile": true, "env": true, "go": true,
	"js": true, "diff": true, "config": true,
}

func analyzeHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is allowed")
		return
	}
	if !requestLimiter.allow(clientIP(r), time.Now()) {
		w.Header().Set("Retry-After", "30")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests; slow down")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxContentBytes)
	defer r.Body.Close()

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req AnalyzeRequest
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "content exceeds 200 KB")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_request", "request body must be valid JSON matching the contract")
		return
	}

	if len(req.Filename) > maxFilenameLen {
		writeError(w, http.StatusBadRequest, "invalid_request", "filename exceeds 120 characters")
		return
	}
	if strings.TrimSpace(req.Content) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "content must not be empty")
		return
	}
	if strings.Count(req.Content, "\n")+1 > maxContentLines {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "content exceeds 4000 lines")
		return
	}
	kind := req.Kind
	if kind == "" {
		kind = "auto"
	}
	if !validKinds[kind] {
		writeError(w, http.StatusBadRequest, "invalid_request", "unknown kind")
		return
	}
	req.Kind = kind

	writeJSON(w, http.StatusOK, analyze(r.Context(), req))
}

func severityRank(verdict string) int {
	switch verdict {
	case "BLOCK":
		return 3
	case "REVIEW":
		return 2
	default:
		return 1
	}
}

func analyze(ctx context.Context, req AnalyzeRequest) AnalyzeResponse {
	start := time.Now()
	kind := req.Kind
	if kind == "auto" {
		kind = inferKind(req.Filename, req.Content)
	}

	findings := runRules(kind, req.Content)
	rulesVerdict := "NO_ISSUES_FOUND"
	for _, f := range findings {
		if f.Severity == "block" {
			rulesVerdict = "BLOCK"
			break
		}
		rulesVerdict = "REVIEW"
	}

	if rulesVerdict == "BLOCK" {

		return AnalyzeResponse{
			Verdict:    "BLOCK",
			Confidence: 0,
			Degraded:   false,
			AIUsed:     false,
			DurationMS: time.Since(start).Milliseconds(),
			Summary:    "Blocking security findings detected by the rules engine.",
			Findings:   findings,
			Limitations: "AI was not consulted: a blocking rule already " +
				"decides the verdict, and AI can never lower it.",
		}
	}

	degraded := func(limitations string) AnalyzeResponse {
		return AnalyzeResponse{
			Verdict:     "REVIEW",
			Confidence:  0,
			Degraded:    true,
			AIUsed:      false,
			DurationMS:  time.Since(start).Milliseconds(),
			Summary:     "The AI layer could not complete, so this submission cannot be cleared.",
			Findings:    findings,
			Limitations: limitations,
		}
	}

	if !aiGate.tryAcquire() {
		return degraded("AI capacity is saturated; verdict capped at REVIEW.")
	}
	defer aiGate.release()

	ctx, cancel := context.WithTimeout(ctx, 9500*time.Millisecond)
	defer cancel()
	ai, providerName, ok := analyzeWithAI(ctx, kind, req.Content)
	if !ok {
		return degraded("AI layer unavailable (all providers failed or are unconfigured); verdict capped at REVIEW.")
	}

	final := ai.Verdict
	if severityRank(rulesVerdict) > severityRank(ai.Verdict) {
		final = rulesVerdict
	}
	summary := ai.Summary
	if final == rulesVerdict && rulesVerdict != ai.Verdict {
		summary = "Rules findings require review. AI summary: " + ai.Summary
	}
	limitations := "AI verdict by " + providerName + "."
	if final == "NO_ISSUES_FOUND" && len(req.Content) > aiMaxContentBytes {

		final = "REVIEW"
		summary = "The submission exceeds the AI review window; only part of it was AI-reviewed, so it cannot be cleared."
		limitations = "AI reviewed only the first 32 KB of the submission; verdict capped at REVIEW."
	}
	return AnalyzeResponse{
		Verdict:     final,
		Confidence:  ai.Confidence,
		Degraded:    false,
		AIUsed:      true,
		DurationMS:  time.Since(start).Milliseconds(),
		Summary:     summary,
		Findings:    findings,
		Limitations: limitations,
	}
}

func inferKind(filename, content string) string {
	name := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(name, ".env") || name == ".env":
		return "env"
	case strings.Contains(name, "dockerfile"):
		return "dockerfile"
	case strings.HasSuffix(name, ".go"):
		return "go"
	case strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".ts"):
		return "js"
	case strings.HasSuffix(name, ".diff") || strings.HasSuffix(name, ".patch"):
		return "diff"
	}
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "FROM ") {
			return "dockerfile"
		}
		if strings.HasPrefix(trimmed, "@@") {
			return "diff"
		}
	}
	return "config"
}
