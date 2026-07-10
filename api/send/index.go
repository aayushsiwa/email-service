package send

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"email-service/internal/config"
	"email-service/internal/mail"
)

var logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))

type RequestAddress struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type RequestAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Content     string `json:"content"` // Base64 encoded file content
}

type SendRequest struct {
	From        *RequestAddress     `json:"from"`
	To          []string            `json:"to"`
	Cc          []string            `json:"cc"`
	Bcc         []string            `json:"bcc"`
	Subject     string              `json:"subject"`
	Text        string              `json:"text"`
	Html        string              `json:"html"`
	Attachments []RequestAttachment `json:"attachments"`
}

type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func Handler(w http.ResponseWriter, r *http.Request) {
	// Set headers
	w.Header().Set("Content-Type", "application/json")

	// Allow CORS
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed. Use POST.")
		return
	}

	// Authenticate request
	if !config.ValidateApiKey(r) {
		writeError(w, http.StatusUnauthorized, "Unauthorized: Invalid or missing API key.")
		return
	}

	contentType := r.Header.Get("Content-Type")
	var to, cc, bcc []string
	var subject, textBody, htmlBody string
	var from *RequestAddress
	var attachments []mail.Attachment

	if strings.HasPrefix(contentType, "multipart/form-data") {
		// Parse multipart form (10 MB limit)
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("Failed to parse multipart form: %s", err.Error()))
			return
		}

		subject = r.FormValue("subject")
		textBody = r.FormValue("text")
		htmlBody = r.FormValue("html")

		// Parse Recipient Fields (split comma-separated lists)
		parseFormList := func(val string) []string {
			if val == "" {
				return nil
			}
			var list []string
			for _, p := range strings.Split(val, ",") {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					list = append(list, trimmed)
				}
			}
			return list
		}

		to = parseFormList(r.FormValue("to"))
		cc = parseFormList(r.FormValue("cc"))
		bcc = parseFormList(r.FormValue("bcc"))

		// Parse From settings
		fromAddress := r.FormValue("from_address")
		fromName := r.FormValue("from_name")
		if fromAddress != "" {
			from = &RequestAddress{
				Name:    fromName,
				Address: fromAddress,
			}
		}

		// Read optional uploaded HTML template file
		if htmlFile, _, err := r.FormFile("html_file"); err == nil {
			defer htmlFile.Close()
			var buf bytes.Buffer
			if _, err := io.Copy(&buf, htmlFile); err == nil {
				htmlBody = buf.String()
			}
		}

		// Read optional attachments uploaded under key "attachments"
		if r.MultipartForm != nil && r.MultipartForm.File != nil {
			for key, fileHeaders := range r.MultipartForm.File {
				if key == "html_file" {
					continue
				}
				for _, fh := range fileHeaders {
					if fh.Filename == "" {
						continue
					}
					file, err := fh.Open()
					if err != nil {
						continue
					}
					var buf bytes.Buffer
					if _, err := io.Copy(&buf, file); err == nil {
						attachments = append(attachments, mail.Attachment{
							Filename:    fh.Filename,
							ContentType: fh.Header.Get("Content-Type"),
							Content:     buf.Bytes(),
						})
					}
					file.Close()
				}
			}
		}

	} else {
		// Fallback to JSON Parsing
		var req SendRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("Failed to parse request JSON: %s", err.Error()))
			return
		}

		from = req.From
		to = req.To
		cc = req.Cc
		bcc = req.Bcc
		subject = req.Subject
		textBody = req.Text
		htmlBody = req.Html

		// Parse JSON attachments
		for _, reqAtt := range req.Attachments {
			contentBytes, err := base64.StdEncoding.DecodeString(reqAtt.Content)
			if err != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("Failed to decode base64 attachment '%s': %s", reqAtt.Filename, err.Error()))
				return
			}
			attachments = append(attachments, mail.Attachment{
				Filename:    reqAtt.Filename,
				ContentType: reqAtt.ContentType,
				Content:     contentBytes,
			})
		}
	}

	logger.Info("processing send email request",
		slog.String("content_type", contentType),
		slog.Int("recipients_count", len(to)),
		slog.Int("attachments_count", len(attachments)),
	)

	// Resolve Global SMTP config
	mailCfg, defaultEmail, err := config.GetSMTPConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Configuration error: %s", err.Error()))
		return
	}

	// Construct Email to Send
	email := &mail.Email{
		To:          to,
		Cc:          cc,
		Bcc:         bcc,
		Subject:     subject,
		TextBody:    textBody,
		HtmlBody:    htmlBody,
		Attachments: attachments,
	}

	// Determine Sender details (From)
	// Priority: 1. Request Body, 2. Default SMTP From address (which falls back to no-reply@<smtp-domain>)
	if from != nil && from.Address != "" {
		email.FromName = from.Name
		email.FromAddress = from.Address
	} else {
		email.FromName = defaultEmail.FromName
		email.FromAddress = defaultEmail.FromAddress
	}

	// Basic payload validations
	if len(email.To) == 0 {
		writeError(w, http.StatusBadRequest, "Recipient 'to' list is required and cannot be empty.")
		return
	}
	if email.Subject == "" {
		writeError(w, http.StatusBadRequest, "Email 'subject' is required.")
		return
	}
	if email.TextBody == "" && email.HtmlBody == "" {
		writeError(w, http.StatusBadRequest, "Email body is required (either 'text' or 'html' must be provided).")
		return
	}

	// Send Email
	if err := mail.SendEmail(mailCfg, email); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to send email: %s", err.Error()))
		return
	}

	// Log success
	logger.Info("email sent successfully",
		slog.String("sender", email.FromAddress),
		slog.Any("recipients", email.To),
		slog.String("subject", email.Subject),
		slog.Int("attachments_count", len(email.Attachments)),
	)

	// Return success
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(Response{
		Status:  "success",
		Message: "Email sent successfully",
	})
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	logger.Error("request failed",
		slog.Int("status_code", statusCode),
		slog.String("error", message),
	)
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(Response{
		Status:  "error",
		Message: message,
	})
}
