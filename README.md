# Serverless Go HTTP Email Service

A high-performance, lightweight, and secure serverless HTTP microservice written in Go, designed to deploy on Vercel. It enables caller backends to send emails securely via a single global SMTP provider.

## Features
- **Zero External Dependencies**: Fast compile times, low memory overhead, and minimal latency in cold-start serverless environments.
- **Single Global SMTP Server**: Configured server-side via environment variables (e.g. Mailgun, SendGrid, Amazon SES, or custom SMTP).
- **Flexible Sender Fallbacks**:
  - Callers can define custom sender names and addresses dynamically in the payload.
  - If omitted, the service falls back to `DEFAULT_SENDER_EMAIL` or `SMTP_DEFAULT_FROM_ADDRESS`.
  - If no default is configured, it automatically generates a `no-reply@<smtp-domain>` address by extracting the domain from your SMTP username.
- **Robust Connections**: Automatically supports implicit SSL/TLS (port `465`), STARTTLS (ports `25`, `587`, `2525`), and PLAIN/LOGIN authentication handshakes.
- **Attachments & Direct File Uploads**:
  - Accepts Base64-encoded files in JSON payloads.
  - Accepts direct multi-part form uploads (`multipart/form-data`) for HTML templates (`html_file`) and multiple files (`attachments`).
- **Security Access**: Strict API key authorization check using URL query parameters (`?key=...` or `?api_key=...`), completely independent of headers.
- **Structured JSON Logging**: Leverages standard `log/slog` structured logging for request metrics, success logs, and errors.

---

## Project Structure
```
email-service/
├── api/
│   ├── send/
│   │   ├── index.go         # POST /api/send handler
│   │   └── index_test.go    # Send validation and attachment tests
│   └── health/
│       ├── index.go         # GET /api/health handler
│       └── index_test.go    # Liveness and SMTP validation tests
├── internal/
│   ├── config/
│   │   ├── config.go        # Global SMTP environment config loader
│   │   └── config_test.go
│   └── mail/
│       ├── mailer.go        # SMTP & MIME message compiler
│       └── mailer_test.go
├── cmd/
│   ├── server/
│   │   └── main.go          # Local HTTP development server
│   ├── test_api/
│   │   └── main.go          # HTTP API end-to-end integration test script
│   └── test_send/
│       └── main.go          # Direct SMTP connection check CLI tool
├── go.mod
├── vercel.json              # Vercel deployment route maps
├── .env.example
└── README.md                # Documentation & Setup Guide
```

---

## Deployment & Setup

### 1. Vercel Configuration
Define the following environment variables in your Vercel project settings (or your local `.env` / `.env.local` file). Note that **`SMTP_HOST`**, **`SMTP_USERNAME`**, and **`SMTP_PASSWORD`** are strictly required:

```env
# Optional API Key for security (highly recommended)
API_KEY=your-secure-secret-token

# SMTP Global Configuration (Host, Username, and Password are REQUIRED)
SMTP_HOST=smtp.mailgun.org
SMTP_USERNAME=admin@test.com
SMTP_PASSWORD=your-smtp-password

# SMTP Server Port and Encryption (Optional - Defaults to 587 and starttls)
SMTP_PORT=587
SMTP_ENCRYPTION=starttls

# Default Sender Fallbacks (Optional)
# If not specified, default From Address resolves to: no-reply@test.com
SMTP_DEFAULT_FROM_NAME=System No-Reply
SMTP_DEFAULT_FROM_ADDRESS=no-reply@test.com
DEFAULT_SENDER_EMAIL=no-reply@test.com
```

### 2. Local Testing & Execution

**Run Unit Tests**:
```bash
go test -v ./...
```

**Run Local Dev Server**:
```bash
go run cmd/server/main.go
```
This starts the local server at `http://localhost:3001` mapping the serverless function routes.

**Send a Real SMTP Test Email (Direct SMTP Check)**:
Run the CLI tool to test if your SMTP environment settings are correct by dialing and authenticating directly:
```bash
go run cmd/test_send/main.go <recipient-email> [optional-sender-email]
```

**Test End-to-End HTTP API**:
1. Run the local development server in one terminal:
   ```bash
   go run cmd/server/main.go
   ```
2. In another terminal, run the API test script to send a POST request with authentication:
   ```bash
   go run cmd/test_api/main.go <recipient-email> [optional-server-url]
   ```
*(Make sure you have created your `.env` or `.env.local` file from `.env.example` first).*

---

## API Endpoints

### 1. Send Email (`POST /api/send`)

#### Authentication
Provide the API Key in the URL as a query parameter:
- `?key=your-secure-secret-token` OR
- `?api_key=your-secure-secret-token`

*Content-Type for JSON payloads is `application/json`.*

#### A. JSON Request Payload (with Base64 Attachment)
```json
{
  "from": {
    "name": "My Store",
    "address": "sales@test.com"
  },
  "to": ["customer@example.com"],
  "subject": "Order Confirmation",
  "text": "Hello, your order has been received and is being processed.",
  "html": "<h3>Hello!</h3><p>Your order has been received and is being processed.</p>",
  "attachments": [
    {
      "filename": "invoice.pdf",
      "contentType": "application/pdf",
      "content": "SGVsbG8gV29ybGQ="
    }
  ]
}
```
*Note: If the `from` block is omitted, it defaults to the `no-reply@test.com` fallback address.*

##### Example curl:
```bash
curl -X POST "http://localhost:3001/api/send?key=your-secure-secret-token" \
  -H "Content-Type: application/json" \
  -d '{
    "to": ["customer@example.com"],
    "subject": "Order Confirmation",
    "text": "Hello, your order has been received."
  }'
```

#### B. Multipart Form-Data Request (Direct File Upload)
Send requests directly as standard HTML forms or multipart payloads:

- **Headers**: `Content-Type: multipart/form-data`
- **Form Fields**:
  - `to`: Comma-separated list of recipient emails (required)
  - `cc` / `bcc`: Comma-separated lists of CC/BCC emails (optional)
  - `subject`: String (required)
  - `text` / `html`: Body text (optional)
  - `from_name` / `from_address`: Sender details (optional)
- **Form Files**:
  - `html_file`: Upload an HTML file to extract it and use it as the main HTML body.
  - `attachments`: Upload one or more files directly as email attachments.

##### Example curl:
```bash
curl -X POST "http://localhost:3001/api/send?key=your-secure-secret-token" \
  -F "to=customer@example.com" \
  -F "subject=Order Invoice" \
  -F "text=Please find your invoice attached." \
  -F "attachments=@/path/to/invoice.pdf"
```

---

### 2. Health & SMTP Verification (`GET /api/health`)

#### A. Generic Liveness Check
Pings the microservice to verify it is running.
- **Request**: `GET /api/health`
- **Response**: `200 OK`
  ```json
  {
    "status": "healthy",
    "message": "Email service is running."
  }
  ```
##### Example curl:
```bash
curl -X GET "http://localhost:3001/api/health"
```

#### B. SMTP Connection & Login Auth Check
Initiates a secure connection to the SMTP server, tests handshake/TLS compatibility, and validates credentials.
- **Request**: `GET /api/health?verify=true`
- **Authentication**: You can pass the API key as a query parameter (e.g. `GET /api/health?verify=true&key=your-secure-secret-token`).
- **Response (Success)**: `200 OK`
  ```json
  {
    "status": "healthy",
    "message": "SMTP connection and authentication verified successfully."
  }
  ```
- **Response (Failure)**: `500 Internal Server Error`
  ```json
  {
    "status": "unhealthy",
    "message": "SMTP verification failed: failed SMTP authentication..."
  }
  ```
##### Example curl:
```bash
curl -X GET "http://localhost:3001/api/health?verify=true&key=your-secure-secret-token"
```

---

## Client Integration Example (TypeScript)

Use this inside your caller backends (e.g. Next.js server actions, Express controllers) to call the email API:

```typescript
import axios from 'axios';

interface SendEmailParams {
  to: string[];
  subject: string;
  text: string;
  html?: string;
  from?: {
    name: string;
    address: string;
  };
}

export async function sendProjectEmail({
  to,
  subject,
  text,
  html,
  from,
}: SendEmailParams) {
  const serviceUrl =
    process.env.EMAIL_SERVICE_URL ||
    'https://your-email-service.vercel.app/api/send';
  const apiKey = process.env.EMAIL_SERVICE_API_KEY;

  // Pass the API key as a query parameter (?key=...)
  const requestUrl = apiKey ? `${serviceUrl}?key=${apiKey}` : serviceUrl;

  try {
    const response = await axios.post(
      requestUrl,
      {
        from, // Optional: if omitted, will send from no-reply@test.com
        to,
        subject,
        text,
        html,
      },
      {
        headers: {
          'Content-Type': 'application/json',
        },
      }
    );
    return response.data;
  } catch (error: any) {
    console.error(
      'Failed to send email:',
      error.response?.data || error.message
    );
    throw new Error(error.response?.data?.message || 'Email delivery failed');
  }
}
```
