package config

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestValidateApiKey(t *testing.T) {
	// 1. With no key configured
	os.Setenv("API_KEY", "")
	req := httptest.NewRequest(http.MethodGet, "/api/send?key=any-key", nil)
	if !ValidateApiKey(req) {
		t.Errorf("ValidateApiKey should return true if API_KEY is not set")
	}

	// 2. With key configured
	os.Setenv("API_KEY", "super-secret")
	defer os.Unsetenv("API_KEY")

	// Test correct key via 'key' Query Parameter
	reqKey := httptest.NewRequest(http.MethodPost, "/api/send?key=super-secret", nil)
	if !ValidateApiKey(reqKey) {
		t.Errorf("ValidateApiKey failed with correct 'key' query parameter")
	}

	// Test correct key via 'api_key' Query Parameter
	reqApiKey := httptest.NewRequest(http.MethodPost, "/api/send?api_key=super-secret", nil)
	if !ValidateApiKey(reqApiKey) {
		t.Errorf("ValidateApiKey failed with correct 'api_key' query parameter")
	}

	// Test correct key via Authorization Header (should fail now as header support is removed)
	reqHeaderAuth := httptest.NewRequest(http.MethodPost, "/api/send", nil)
	reqHeaderAuth.Header.Set("Authorization", "Bearer super-secret")
	if ValidateApiKey(reqHeaderAuth) {
		t.Errorf("ValidateApiKey should fail with header authentication")
	}

	// Test correct key via X-API-Key Header (should fail now as header support is removed)
	reqHeaderXKey := httptest.NewRequest(http.MethodPost, "/api/send", nil)
	reqHeaderXKey.Header.Set("X-API-Key", "super-secret")
	if ValidateApiKey(reqHeaderXKey) {
		t.Errorf("ValidateApiKey should fail with X-API-Key header authentication")
	}

	// Test wrong key
	reqWrong := httptest.NewRequest(http.MethodPost, "/api/send?key=wrong-key", nil)
	if ValidateApiKey(reqWrong) {
		t.Errorf("ValidateApiKey passed with incorrect key query parameter")
	}
}

func TestGetSMTPConfig_MissingEnv(t *testing.T) {
	// Clear env variables to test errors
	os.Unsetenv("SMTP_HOST")
	os.Unsetenv("SMTP_PORT")
	os.Unsetenv("SMTP_USERNAME")
	os.Unsetenv("SMTP_PASSWORD")

	_, _, err := GetSMTPConfig()
	if err == nil {
		t.Fatal("expected error when SMTP env variables are missing, got nil")
	}
	if !strings.Contains(err.Error(), "SMTP_HOST") {
		t.Errorf("expected error message to mention SMTP_HOST, got %v", err)
	}

	os.Setenv("SMTP_HOST", "smtp.test.com")
	defer os.Unsetenv("SMTP_HOST")

	_, _, err = GetSMTPConfig()
	if err == nil || !strings.Contains(err.Error(), "SMTP_USERNAME") {
		t.Errorf("expected error to mention SMTP_USERNAME, got %v", err)
	}

	os.Setenv("SMTP_USERNAME", "user@test.com")
	defer os.Unsetenv("SMTP_USERNAME")

	_, _, err = GetSMTPConfig()
	if err == nil || !strings.Contains(err.Error(), "SMTP_PASSWORD") {
		t.Errorf("expected error to mention SMTP_PASSWORD, got %v", err)
	}
}

func TestGetSMTPConfig_Valid(t *testing.T) {
	os.Setenv("SMTP_HOST", "smtp.custom.com")
	os.Setenv("SMTP_PORT", "465")
	os.Setenv("SMTP_USERNAME", "custom-user@test.org")
	os.Setenv("SMTP_PASSWORD", "custom-pass")
	os.Setenv("SMTP_DEFAULT_FROM_NAME", "Custom Mailer")
	defer func() {
		os.Unsetenv("SMTP_HOST")
		os.Unsetenv("SMTP_PORT")
		os.Unsetenv("SMTP_USERNAME")
		os.Unsetenv("SMTP_PASSWORD")
		os.Unsetenv("SMTP_DEFAULT_FROM_NAME")
	}()

	cfg, defaultEmail, err := GetSMTPConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Host != "smtp.custom.com" || cfg.Port != 465 || cfg.Username != "custom-user@test.org" || cfg.Password != "custom-pass" || cfg.Encryption != "ssl" {
		t.Errorf("resolved configuration does not match custom env values: %+v", cfg)
	}

	if defaultEmail.FromName != "Custom Mailer" || defaultEmail.FromAddress != "no-reply@test.org" {
		t.Errorf("resolved default email does not match custom env values: %+v", defaultEmail)
	}
}

func TestGetSMTPConfig_DefaultSenderEmail(t *testing.T) {
	os.Setenv("SMTP_HOST", "smtp.custom.com")
	os.Setenv("SMTP_USERNAME", "custom-user@test.org")
	os.Setenv("SMTP_PASSWORD", "custom-pass")
	os.Setenv("DEFAULT_SENDER_EMAIL", "default-fallback@test.org")
	defer func() {
		os.Unsetenv("SMTP_HOST")
		os.Unsetenv("SMTP_USERNAME")
		os.Unsetenv("SMTP_PASSWORD")
		os.Unsetenv("DEFAULT_SENDER_EMAIL")
	}()

	_, defaultEmail, err := GetSMTPConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if defaultEmail.FromAddress != "default-fallback@test.org" {
		t.Errorf("expected default fallback address default-fallback@test.org, got %s", defaultEmail.FromAddress)
	}
}
