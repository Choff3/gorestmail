# gorestmail

A minimal Go REST API with a single POST endpoint that sends emails via SMTP.

## Files

| File | Description |
|---|---|
| `main.go` | API server source |
| `go.mod` | Go module definition |
| `config.json` | SMTP configuration (edit before use) |
| `Dockerfile` | Multi-stage Docker build |

## Configuration

Edit `config.json` before running:

```json
{
  "smtp_server": "smtp.gmail.com",
  "smtp_port": 587,
  "use_tls": true,
  "username": "your-email@gmail.com",
  "password": "your-app-password",
  "from_address": "your-email@gmail.com"
}
```

> **Gmail tip:** Use an [App Password](https://myaccount.google.com/apppasswords), not your regular Gmail password.

### Config fields

| Field | Description |
|---|---|
| `smtp_server` | SMTP hostname |
| `smtp_port` | SMTP port (587 = STARTTLS, 465 = implicit TLS, 25 = plain) |
| `use_tls` | `true` → STARTTLS (port 587). `false` → plain/implicit |
| `username` | SMTP login username |
| `password` | SMTP login password / app password |
| `from_address` | The `From:` address on sent emails |

## Running locally

```bash
go run main.go
```

Override the config path or port with environment variables:

```bash
CONFIG_PATH=/etc/myconfig.json PORT=9090 go run main.go
```

## Docker

```bash
docker run -p 6245:6245 -v ./config.json:/app/config.json choff3/gorestmail
```

## API

### POST /send-email

Send as `multipart/form-data`.

| Field | Type | Required | Description |
|---|---|---|---|
| `subject` | string | ✅ | Email subject |
| `recipient` | string | ✅ | Recipient email address |
| `body` | string | ❌ | Plain-text email body |
| `file` | file | ❌ | File attachment |

#### Success response `200`
```json
{ "success": true, "message": "email sent successfully" }
```

#### Error response `4xx / 5xx`
```json
{ "success": false, "message": "description of the error" }
```

#### Example

```bash
curl -X POST http://localhost:6245/send-email \
  -F "subject=Hello from the API" \
  -F "recipient=someone@example.com" \
  -F "body=This is the email body." \
  -F "file=@/path/to/attachment.pdf"
```
