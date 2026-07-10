package send

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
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

func TestHandler_MethodNotAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/send", nil)
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("expected status 405, got %d", resp.StatusCode)
	}

	var body Response
	json.NewDecoder(resp.Body).Decode(&body)
	if body.Status != "error" || !strings.Contains(body.Message, "Method not allowed") {
		t.Errorf("unexpected error message: %+v", body)
	}
}

func TestHandler_Unauthorized(t *testing.T) {
	os.Setenv("API_KEY", "secret-key")
	defer os.Unsetenv("API_KEY")

	req := httptest.NewRequest(http.MethodPost, "/api/send?key=wrong-key", bytes.NewBuffer([]byte("{}")))
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", resp.StatusCode)
	}
}

func TestHandler_BadRequest_InvalidJson(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBuffer([]byte(`{invalid-json`)))
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}
}

func TestHandler_BadRequest_MissingTo(t *testing.T) {
	reqBody := []byte(`{
		"subject": "Hello",
		"text": "World"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBuffer(reqBody))
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}
	var body Response
	json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(body.Message, "Recipient 'to' list is required") {
		t.Errorf("expected Recipient 'to' list error, got %s", body.Message)
	}
}

func TestHandler_BadRequest_MissingBody(t *testing.T) {
	reqBody := []byte(`{
		"to": ["test@example.com"],
		"subject": "Hello"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBuffer(reqBody))
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}
	var body Response
	json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(body.Message, "Email body is required") {
		t.Errorf("expected Email body is required error, got %s", body.Message)
	}
}

func TestHandler_MultipartForm_ConnectionAttempt(t *testing.T) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	writer.WriteField("to", "recipient@test.com")
	writer.WriteField("subject", "Test Subject")
	writer.WriteField("text", "Test Body")

	part, _ := writer.CreateFormFile("html_file", "template.html")
	part.Write([]byte("<h1>Hello World</h1>"))

	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/send", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	// Should fail with 500 Internal Server Error because it attempts connection to 127.0.0.1:9999
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", resp.StatusCode)
	}

	var respBody Response
	json.NewDecoder(resp.Body).Decode(&respBody)
	if !strings.Contains(respBody.Message, "Failed to send email") || !strings.Contains(respBody.Message, "connection refused") {
		t.Errorf("expected connection refused error, got %s", respBody.Message)
	}
}

func TestHandler_JsonAttachments(t *testing.T) {
	reqBody := []byte(`{
		"to": ["test@example.com"],
		"subject": "Hello",
		"text": "Body",
		"attachments": [
			{
				"filename": "test.txt",
				"contentType": "text/plain",
				"content": "not-valid-base64-!!!"
			}
		]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/send", bytes.NewBuffer(reqBody))
	w := httptest.NewRecorder()

	Handler(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", resp.StatusCode)
	}

	var body Response
	json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(body.Message, "Failed to decode base64 attachment") {
		t.Errorf("expected base64 decoding error, got %s", body.Message)
	}
}
