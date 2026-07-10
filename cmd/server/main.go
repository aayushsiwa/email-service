package main

import (
	"log"
	"net/http"
	"os"

	"email-service/api/health"
	"email-service/api/send"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}

	// Route local requests to our Vercel function handlers
	http.HandleFunc("/api/send", send.Handler)
	http.HandleFunc("/api/health", health.Handler)

	log.Printf("Starting local development server on http://localhost:%s\n", port)
	log.Printf("Send POST requests to http://localhost:%s/api/send\n", port)
	log.Printf("Send GET requests to http://localhost:%s/api/health\n", port)

	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
