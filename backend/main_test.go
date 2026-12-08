package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthz(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	healthHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("expected body to contain ok, got %s", rec.Body.String())
	}
}

func TestHealthzMethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()

	healthHandler(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", rec.Code)
	}
}
func TestAnalyzeBlocksSecret(t *testing.T) {
	    body := `{"kind":"env","content":"DB_PASSWORD=FakePassword123456"}`
    req := httptest.NewRequest(http.MethodPost, "/api/analyze", strings.NewReader(body))
    req.RemoteAddr = "192.0.2.10:1234"
    rec := httptest.NewRecorder()
	    analyzeHandler(rec, req)

    if rec.Code != http.StatusOK {
        t.Fatalf("expected status 200, got %d", rec.Code)
    }
    got := rec.Body.String()
    if !strings.Contains(got, `"verdict":"BLOCK"`) {
        t.Fatalf("expected BLOCK verdict, got %s", got)
    }
    if !strings.Contains(got, `"rule_id":"SECRET_ASSIGNMENT"`) {
        t.Fatalf("expected SECRET_ASSIGNMENT finding, got %s", got)
    }
    if !strings.Contains(got, `"ai_used":false`) {
        t.Fatalf("expected ai_used false, got %s", got)
    }
}
func TestAnalyzeContractErrors(t *testing.T) {
    cases := []struct {
        name       string
        method     string
        ip         string
        body       string
        wantStatus int
        wantCode   string
    }{
        {"malformed JSON", http.MethodPost, "192.0.2.21:1234", `{`, http.StatusBadRequest, "invalid_request"},
        {"unknown field", http.MethodPost, "192.0.2.22:1234", `{"kind":"env","content":"x=1","bogus":true}`, http.StatusBadRequest, "invalid_request"},
        {"empty content", http.MethodPost, "192.0.2.23:1234", `{"kind":"env","content":""}`, http.StatusBadRequest, "invalid_request"},
        {"unknown kind", http.MethodPost, "192.0.2.24:1234", `{"kind":"yaml","content":"x=1"}`, http.StatusBadRequest, "invalid_request"},
        {"wrong method", http.MethodGet, "192.0.2.25:1234", ``, http.StatusMethodNotAllowed, "method_not_allowed"},
        {"oversized content", http.MethodPost, "192.0.2.26:1234", `{"kind":"env","content":"` + strings.Repeat("a", 210000) + `"}`, http.StatusRequestEntityTooLarge, "payload_too_large"},
    }
    for _, tc := range cases {
        t.Run(tc.name, func(t *testing.T) {
            req := httptest.NewRequest(tc.method, "/api/analyze", strings.NewReader(tc.body))
            req.RemoteAddr = tc.ip
            rec := httptest.NewRecorder()

            analyzeHandler(rec, req)

            if rec.Code != tc.wantStatus {
                t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
            }
            if !strings.Contains(rec.Body.String(), `"code":"`+tc.wantCode+`"`) {
                t.Fatalf("expected error code %s, got %s", tc.wantCode, rec.Body.String())
            }
        })
    }
}
