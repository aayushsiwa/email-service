package mail

import (
	"strings"
	"testing"
)

func TestExtractEmailAddress(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"john@example.com", "john@example.com"},
		{"John Doe <john@example.com>", "john@example.com"},
		{"<john@example.com>", "john@example.com"},
		{"  john@example.com  ", "john@example.com"},
	}

	for _, test := range tests {
		result := extractEmailAddress(test.input)
		if result != test.expected {
			t.Errorf("extractEmailAddress(%q) = %q; expected %q", test.input, result, test.expected)
		}
	}
}

func TestFormatAddress(t *testing.T) {
	// Simple email with no name
	if formatAddress("", "test@test.com") != "test@test.com" {
		t.Errorf("formatAddress with no name failed")
	}

	// Email with name (encodes using RFC 2047)
	res := formatAddress("John", "test@test.com")
	if !strings.Contains(res, "test@test.com") || !strings.HasPrefix(res, "=?UTF-8?B?") {
		t.Errorf("formatAddress with name failed: %s", res)
	}
}

func TestBuildMimeMessage(t *testing.T) {
	// 1. Text only
	emailText := &Email{
		FromName:    "Sender",
		FromAddress: "sender@example.com",
		To:          []string{"to1@example.com"},
		Subject:     "Test Subject",
		TextBody:    "Hello World",
	}
	msgText, err := buildMimeMessage(emailText)
	if err != nil {
		t.Fatalf("failed to build text mime message: %v", err)
	}
	msgStr := string(msgText)
	if !strings.Contains(msgStr, "Content-Type: text/plain") {
		t.Errorf("expected text/plain content type")
	}

	// 2. HTML only
	emailHtml := &Email{
		FromName:    "Sender",
		FromAddress: "sender@example.com",
		To:          []string{"to1@example.com"},
		Subject:     "Test Subject",
		HtmlBody:    "<h1>Hello World</h1>",
	}
	msgHtml, err := buildMimeMessage(emailHtml)
	if err != nil {
		t.Fatalf("failed to build HTML mime message: %v", err)
	}
	msgHtmlStr := string(msgHtml)
	if !strings.Contains(msgHtmlStr, "Content-Type: text/html") {
		t.Errorf("expected text/html content type")
	}

	// 3. Alternative (Both HTML and Text)
	emailAlt := &Email{
		FromName:    "Sender",
		FromAddress: "sender@example.com",
		To:          []string{"to1@example.com"},
		Subject:     "Test Subject",
		TextBody:    "Hello World",
		HtmlBody:    "<h1>Hello World</h1>",
	}
	msgAlt, err := buildMimeMessage(emailAlt)
	if err != nil {
		t.Fatalf("failed to build alternative mime message: %v", err)
	}
	msgAltStr := string(msgAlt)
	if !strings.Contains(msgAltStr, "Content-Type: multipart/alternative") {
		t.Errorf("expected multipart/alternative content type")
	}
	if !strings.Contains(msgAltStr, "Content-Type: text/plain") || !strings.Contains(msgAltStr, "Content-Type: text/html") {
		t.Errorf("expected both text/plain and text/html boundaries")
	}
}
