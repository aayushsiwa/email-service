package health

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"email-service/internal/config"
	"email-service/internal/mail"
)

var logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))

type HealthResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

func Handler(w http.ResponseWriter, r *http.Request) {
	// Set headers
	w.Header().Set("Content-Type", "application/json")

	// Allow CORS
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed. Use GET.")
		return
	}

	verify := r.URL.Query().Get("verify")
	if verify != "true" {
		// Generic health check passes immediately
		logger.Info("generic health check passed")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(HealthResponse{
			Status:  "healthy",
			Message: "Email service is running.",
		})
		return
	}

	logger.Info("processing SMTP connection verification check")

	// Validate API Key for credential verification checks
	if !config.ValidateApiKey(r) {
		writeError(w, http.StatusUnauthorized, "Unauthorized: Invalid or missing API key.")
		return
	}

	// Resolve the global SMTP config
	mailCfg, _, err := config.GetSMTPConfig()
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Configuration error: %s", err.Error()))
		return
	}

	// Verify SMTP Connection & Auth
	if err := mail.VerifySMTP(mailCfg); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("SMTP verification failed: %s", err.Error()))
		return
	}

	logger.Info("SMTP verification successful")

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(HealthResponse{
		Status:  "healthy",
		Message: "SMTP connection and authentication verified successfully.",
	})
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	logger.Error("health check failed",
		slog.Int("status_code", statusCode),
		slog.String("error", message),
	)
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(HealthResponse{
		Status:  "unhealthy",
		Message: message,
	})
}
