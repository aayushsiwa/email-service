package health

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	// Set dummy SMTP configuration for tests to prevent real delivery attempts
	os.Setenv("SMTP_HOST", "127.0.0.1")
	os.Setenv("SMTP_PORT", "9999") // Unused port to guarantee connection refused
	os.Setenv("SMTP_USERNAME", "admin@test.com")
	os.Setenv("SMTP_PASSWORD", "testpass")

	code := m.Run()

	os.Unsetenv("SMTP_HOST")
	os.Unsetenv("SMTP_PORT")
	os.Unsetenv("SMTP_USERNAME")
	os.Unsetenv("SMTP_PASSWORD")

	os.Exit(code)
}

func TestHandler_GenericHealthCheck(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected status 200, got %d", resp.StatusCode)
	}

	var body HealthResponse
	json.NewDecoder(resp.Body).Decode(&body)
	if body.Status != "healthy" || !strings.Contains(body.Message, "Email service is running") {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestHandler_MethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/health", nil)
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", resp.StatusCode)
	}
}

func TestHandler_Unauthorized(t *testing.T) {
	os.Setenv("API_KEY", "secret-token")
	defer os.Unsetenv("API_KEY")

	req := httptest.NewRequest(http.MethodGet, "/api/health?verify=true&key=wrong-token", nil)
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", resp.StatusCode)
	}
}

func TestHandler_SMTPVerificationFailure(t *testing.T) {
	os.Setenv("API_KEY", "secret-token")
	defer os.Unsetenv("API_KEY")

	req := httptest.NewRequest(http.MethodGet, "/api/health?verify=true&key=secret-token", nil)
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	// Should fail with 500 because it attempts to dial 127.0.0.1:9999
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", resp.StatusCode)
	}

	var body HealthResponse
	json.NewDecoder(resp.Body).Decode(&body)
	if body.Status != "unhealthy" || !strings.Contains(body.Message, "SMTP verification failed") {
		t.Errorf("unexpected body: %+v", body)
	}
}
