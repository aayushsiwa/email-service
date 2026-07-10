package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"email-service/internal/config"
	"email-service/internal/mail"
)

func main() {
	// Attempt to load .env and .env.local files
	loadEnv(".env")
	loadEnv(".env.local")

	args := os.Args[1:]
	if len(args) < 1 {
		fmt.Println("Usage: go run cmd/test_send/main.go <recipient-email> [optional-sender-email]")
		fmt.Println("Example: go run cmd/test_send/main.go buyer@gmail.com sales@fruitseller.com")
		os.Exit(1)
	}

	recipient := args[0]
	customSender := ""
	if len(args) > 1 {
		customSender = args[1]
	}

	fmt.Println("Loading global SMTP configuration...")
	mailCfg, defaultEmail, err := config.GetSMTPConfig()
	if err != nil {
		log.Fatalf("Error resolving SMTP config: %v\nMake sure the environment variables are set in your .env or .env.local file.", err)
	}

	// Resolve Sender Details
	fromName := defaultEmail.FromName
	fromAddress := defaultEmail.FromAddress

	if customSender != "" {
		fromAddress = customSender
		fromName = "Custom Sender"
	}

	fmt.Printf("SMTP Server: %s:%d (Encryption: %s)\n", mailCfg.Host, mailCfg.Port, mailCfg.Encryption)
	fmt.Printf("Sending From: %s <%s>\n", fromName, fromAddress)
	fmt.Printf("Sending To:   %s\n", recipient)

	email := &mail.Email{
		FromName:    fromName,
		FromAddress: fromAddress,
		To:          []string{recipient},
		Subject:     "Test Email from Go Global SMTP Service",
		TextBody:    "Hello! This is a plain text test email sent from your Go global SMTP email service.",
		HtmlBody:    "<h1>Hello!</h1><p>This is a <strong>HTML</strong> test email sent from your Go global SMTP email service.</p>",
	}

	fmt.Println("Connecting to SMTP server and sending email...")
	err = mail.SendEmail(mailCfg, email)
	if err != nil {
		log.Fatalf("Failed to send email: %v\n", err)
	}

	fmt.Println("Success! Test email sent successfully.")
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
