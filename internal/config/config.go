package config

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"email-service/internal/mail"
)

// ValidateApiKey checks if API key validation is active and matches the request key.
// It checks the 'key' and 'api_key' query parameters.
func ValidateApiKey(r *http.Request) bool {
	expectedKey := os.Getenv("API_KEY")
	if expectedKey == "" {
		// If no global API_KEY is set, bypass authentication
		return true
	}

	// Extract from query parameters
	requestKey := r.URL.Query().Get("key")
	if requestKey == "" {
		requestKey = r.URL.Query().Get("api_key")
	}

	requestKey = strings.TrimSpace(requestKey)
	return requestKey == expectedKey
}

// GetSMTPConfig retrieves the global SMTP configuration from environment variables.
// It returns an error if SMTP_HOST, SMTP_USERNAME, or SMTP_PASSWORD are not configured.
func GetSMTPConfig() (*mail.MailConfig, *mail.Email, error) {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		return nil, nil, fmt.Errorf("SMTP_HOST environment variable is not configured")
	}

	portStr := os.Getenv("SMTP_PORT")
	port := 587 // Default port fallback if not configured
	if portStr != "" {
		var err error
		port, err = strconv.Atoi(portStr)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid SMTP_PORT: %w", err)
		}
	}

	username := os.Getenv("SMTP_USERNAME")
	if username == "" {
		return nil, nil, fmt.Errorf("SMTP_USERNAME environment variable is not configured")
	}

	password := os.Getenv("SMTP_PASSWORD")
	if password == "" {
		return nil, nil, fmt.Errorf("SMTP_PASSWORD environment variable is not configured")
	}

	encryption := os.Getenv("SMTP_ENCRYPTION")
	if encryption == "" {
		if port == 465 {
			encryption = "ssl"
		} else {
			encryption = "starttls"
		}
	}

	fromName := os.Getenv("SMTP_DEFAULT_FROM_NAME")
	if fromName == "" {
		fromName = "No Reply"
	}

	fromAddress := os.Getenv("SMTP_DEFAULT_FROM_ADDRESS")
	if fromAddress == "" {
		fromAddress = os.Getenv("DEFAULT_SENDER_EMAIL")
	}
	if fromAddress == "" {
		// Extract domain from username to build fallback: no-reply@<domain>
		domain := "test.com"
		if idx := strings.Index(username, "@"); idx >= 0 {
			domain = username[idx+1:]
		}
		fromAddress = "no-reply@" + domain
	}

	cfg := &mail.MailConfig{
		Host:       host,
		Port:       port,
		Username:   username,
		Password:   password,
		Encryption: encryption,
	}

	defaultEmail := &mail.Email{
		FromName:    fromName,
		FromAddress: fromAddress,
	}

	return cfg, defaultEmail, nil
}
