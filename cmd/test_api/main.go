package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	// Attempt to load .env and .env.local files
	loadEnv(".env")
	loadEnv(".env.local")

	args := os.Args[1:]
	if len(args) < 1 {
		fmt.Println("Usage: go run cmd/test_api/main.go <recipient-email> [server-url]")
		fmt.Println("Example: go run cmd/test_api/main.go buyer@gmail.com http://localhost:3001")
		os.Exit(1)
	}

	recipient := args[0]
	serverUrl := "http://localhost:3001"
	if len(args) > 1 {
		serverUrl = strings.TrimSuffix(args[1], "/")
	}

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		fmt.Println("Warning: API_KEY environment variable is not defined.")
	}

	// Construct request JSON payload
	payload := map[string]interface{}{
		"to":      []string{recipient},
		"subject": "HTTP API Integration Test Email",
		"text":    "Hello! This test email verifies that the serverless Go HTTP email API works end-to-end.",
		"html":    "<h1>Success!</h1><p>The Go HTTP email API is fully operational.</p>",
	}

	jsonBytes, err := json.Marshal(payload)
	if err != nil {
		log.Fatalf("Failed to marshal JSON payload: %v", err)
	}

	// Build destination endpoint URL utilizing query parameter API Key auth
	reqUrl := fmt.Sprintf("%s/api/send?key=%s", serverUrl, apiKey)
	fmt.Printf("Sending HTTP POST request to: %s/api/send (recipient: %s)...\n", serverUrl, recipient)

	resp, err := http.Post(reqUrl, "application/json", bytes.NewBuffer(jsonBytes))
	if err != nil {
		log.Fatalf("HTTP request failed: %v\nMake sure the local server is running (go run cmd/server/main.go).", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalf("Failed to read response body: %v", err)
	}

	fmt.Printf("Response Status: %s\n", resp.Status)
	fmt.Printf("Response Body:   %s\n", string(body))
}

func loadEnv(filename string) {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	path := filepath.Join(dir, filename)
	file, err := os.Open(path)
	if err != nil {
		return // Skip if file is missing
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			val = strings.Trim(val, `"'`)
			os.Setenv(key, val)
		}
	}
}
