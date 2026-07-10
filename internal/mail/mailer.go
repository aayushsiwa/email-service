package mail

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
)

type MailConfig struct {
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption string // "ssl", "tls", "starttls", "none"
}

type Attachment struct {
	Filename    string
	ContentType string
	Content     []byte
}

type Email struct {
	FromName    string
	FromAddress string
	To          []string
	Cc          []string
	Bcc         []string
	Subject     string
	TextBody    string
	HtmlBody    string
	Attachments []Attachment
}

// loginAuth implements smtp.Auth for LOGIN authentication mechanism.
type loginAuth struct {
	username, password string
	step               int
}

func LoginAuth(username, password string) smtp.Auth {
	return &loginAuth{username: username, password: password}
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch a.step {
	case 0:
		a.step++
		return []byte(a.username), nil
	case 1:
		a.step++
		return []byte(a.password), nil
	default:
		return nil, fmt.Errorf("unexpected state in LOGIN auth")
	}
}

// SendEmail sends an email based on the provided configuration.
func SendEmail(cfg *MailConfig, email *Email) error {
	msg, err := buildMimeMessage(email)
	if err != nil {
		return fmt.Errorf("failed to build MIME message: %w", err)
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))

	// Determine if implicit TLS/SSL is needed
	useImplicitTLS := strings.ToLower(cfg.Encryption) == "ssl" ||
		strings.ToLower(cfg.Encryption) == "tls" ||
		cfg.Port == 465

	var conn net.Conn
	if useImplicitTLS {
		tlsConfig := &tls.Config{
			ServerName: cfg.Host,
		}
		conn, err = tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("failed to connect via TLS to %s: %w", addr, err)
		}
	} else {
		conn, err = net.Dial("tcp", addr)
		if err != nil {
			return fmt.Errorf("failed to connect via TCP to %s: %w", addr, err)
		}
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return fmt.Errorf("failed to create SMTP client: %w", err)
	}
	defer client.Close()

	// If using STARTTLS
	if !useImplicitTLS && strings.ToLower(cfg.Encryption) != "none" {
		tlsConfig := &tls.Config{
			ServerName: cfg.Host,
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("failed STARTTLS handshake: %w", err)
		}
	}

	// Authenticate if credentials are provided
	if cfg.Username != "" && cfg.Password != "" {
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
		if err = client.Auth(auth); err != nil {
			// Fallback to LOGIN auth if PLAIN fails
			loginAuth := LoginAuth(cfg.Username, cfg.Password)
			if err = client.Auth(loginAuth); err != nil {
				return fmt.Errorf("failed SMTP authentication (tried PLAIN and LOGIN): %w", err)
			}
		}
	}

	if err = client.Mail(email.FromAddress); err != nil {
		return fmt.Errorf("failed to set SMTP envelope sender: %w", err)
	}

	// Envelope recipients include To, Cc, Bcc
	var allRecipients []string
	allRecipients = append(allRecipients, email.To...)
	allRecipients = append(allRecipients, email.Cc...)
	allRecipients = append(allRecipients, email.Bcc...)

	for _, rcpt := range allRecipients {
		cleanRcpt := extractEmailAddress(rcpt)
		if cleanRcpt == "" {
			continue
		}
		if err = client.Rcpt(cleanRcpt); err != nil {
			return fmt.Errorf("failed to set SMTP recipient (%s): %w", cleanRcpt, err)
		}
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to open SMTP data writer: %w", err)
	}
	defer w.Close()

	_, err = w.Write(msg)
	if err != nil {
		return fmt.Errorf("failed to write message body: %w", err)
	}

	return nil
}

// buildMimeMessage constructs a complete MIME message (supporting attachments via multipart/mixed)
func buildMimeMessage(email *Email) ([]byte, error) {
	var sb strings.Builder

	// Set Headers
	sb.WriteString(fmt.Sprintf("From: %s\r\n", formatAddress(email.FromName, email.FromAddress)))
	sb.WriteString(fmt.Sprintf("To: %s\r\n", strings.Join(email.To, ", ")))
	if len(email.Cc) > 0 {
		sb.WriteString(fmt.Sprintf("Cc: %s\r\n", strings.Join(email.Cc, ", ")))
	}
	sb.WriteString(fmt.Sprintf("Subject: %s\r\n", encodeRFC2047(email.Subject)))
	sb.WriteString("MIME-Version: 1.0\r\n")

	hasAttachments := len(email.Attachments) > 0

	if hasAttachments {
		mixedBoundary := "MIME_boundary_mixed_" + generateRandomBoundary()
		sb.WriteString(fmt.Sprintf("Content-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n", mixedBoundary))

		// Write Email Body Part (nested alternative or single body)
		sb.WriteString(fmt.Sprintf("--%s\r\n", mixedBoundary))
		bodyBytes, err := buildBodyPart(email)
		if err != nil {
			return nil, err
		}
		sb.Write(bodyBytes)
		sb.WriteString("\r\n")

		// Write Attachments
		for _, att := range email.Attachments {
			sb.WriteString(fmt.Sprintf("--%s\r\n", mixedBoundary))
			contentType := att.ContentType
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			sb.WriteString(fmt.Sprintf("Content-Type: %s; name=\"%s\"\r\n", contentType, encodeRFC2047(att.Filename)))
			sb.WriteString(fmt.Sprintf("Content-Disposition: attachment; filename=\"%s\"\r\n", encodeRFC2047(att.Filename)))
			sb.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
			sb.WriteString(chunkBase64(base64.StdEncoding.EncodeToString(att.Content)))
			sb.WriteString("\r\n\r\n")
		}

		// End mixed boundary
		sb.WriteString(fmt.Sprintf("--%s--\r\n", mixedBoundary))
	} else {
		// No attachments: build standard body MIME directly
		bodyBytes, err := buildBodyPart(email)
		if err != nil {
			return nil, err
		}
		sb.Write(bodyBytes)
	}

	return []byte(sb.String()), nil
}

func buildBodyPart(email *Email) ([]byte, error) {
	var sb strings.Builder
	hasText := email.TextBody != ""
	hasHtml := email.HtmlBody != ""

	if hasText && hasHtml {
		boundary := "MIME_boundary_alternative_" + generateRandomBoundary()
		sb.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary))

		// Plain text part
		sb.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		sb.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
		sb.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		sb.WriteString(chunkBase64(base64.StdEncoding.EncodeToString([]byte(email.TextBody))))
		sb.WriteString("\r\n\r\n")

		// HTML part
		sb.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		sb.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
		sb.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		sb.WriteString(chunkBase64(base64.StdEncoding.EncodeToString([]byte(email.HtmlBody))))
		sb.WriteString("\r\n\r\n")

		// End boundary
		sb.WriteString(fmt.Sprintf("--%s--", boundary))
	} else if hasHtml {
		sb.WriteString("Content-Type: text/html; charset=\"UTF-8\"\r\n")
		sb.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		sb.WriteString(chunkBase64(base64.StdEncoding.EncodeToString([]byte(email.HtmlBody))))
	} else {
		// Default to plain text
		sb.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
		sb.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		sb.WriteString(chunkBase64(base64.StdEncoding.EncodeToString([]byte(email.TextBody))))
	}

	return []byte(sb.String()), nil
}

func encodeRFC2047(s string) string {
	return "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
}

func formatAddress(name, address string) string {
	if name == "" {
		return address
	}
	return fmt.Sprintf("%s <%s>", encodeRFC2047(name), address)
}

func extractEmailAddress(addr string) string {
	if idx := strings.Index(addr, "<"); idx >= 0 {
		if endIdx := strings.Index(addr[idx:], ">"); endIdx >= 0 {
			return strings.TrimSpace(addr[idx+1 : idx+endIdx])
		}
	}
	return strings.TrimSpace(addr)
}

func generateRandomBoundary() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		// Fallback boundary if random fails
		return "static_alternative_boundary_123"
	}
	return fmt.Sprintf("%x", b)
}

func chunkBase64(s string) string {
	var chunks []string
	for len(s) > 76 {
		chunks = append(chunks, s[:76])
		s = s[76:]
	}
	if len(s) > 0 {
		chunks = append(chunks, s)
	}
	return strings.Join(chunks, "\r\n")
}

// VerifySMTP dials the SMTP server and authenticates to verify credentials.
func VerifySMTP(cfg *MailConfig) error {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))

	useImplicitTLS := strings.ToLower(cfg.Encryption) == "ssl" ||
		strings.ToLower(cfg.Encryption) == "tls" ||
		cfg.Port == 465

	var conn net.Conn
	var err error
	if useImplicitTLS {
		tlsConfig := &tls.Config{
			ServerName: cfg.Host,
		}
		conn, err = tls.Dial("tcp", addr, tlsConfig)
		if err != nil {
			return fmt.Errorf("failed to connect via TLS to %s: %w", addr, err)
		}
	} else {
		conn, err = net.Dial("tcp", addr)
		if err != nil {
			return fmt.Errorf("failed to connect via TCP to %s: %w", addr, err)
		}
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return fmt.Errorf("failed to create SMTP client: %w", err)
	}
	defer client.Close()

	if !useImplicitTLS && strings.ToLower(cfg.Encryption) != "none" {
		tlsConfig := &tls.Config{
			ServerName: cfg.Host,
		}
		if err = client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("failed STARTTLS handshake: %w", err)
		}
	}

	if cfg.Username != "" && cfg.Password != "" {
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
		if err = client.Auth(auth); err != nil {
			loginAuth := LoginAuth(cfg.Username, cfg.Password)
			if err = client.Auth(loginAuth); err != nil {
				return fmt.Errorf("failed SMTP authentication (tried PLAIN and LOGIN): %w", err)
			}
		}
	}

	return nil
}
