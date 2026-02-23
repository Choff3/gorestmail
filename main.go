package main

import (
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
)

// Config holds SMTP configuration loaded from config.json.
type Config struct {
	SMTPServer  string `json:"smtp_server"`
	SMTPPort    int    `json:"smtp_port"`
	UseTLS      bool   `json:"use_tls"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	FromAddress string `json:"from_address"`
}

// EmailResponse is the JSON response returned by the API.
type EmailResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

var cfg Config

func loadConfig(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open config: %w", err)
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(&cfg)
}

// buildMessage constructs a MIME multipart email message.
func buildMessage(from, to, subject, body string, attachmentName string, attachment []byte) ([]byte, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	// Top-level headers
	fmt.Fprintf(&buf, "From: %s\r\n", from)
	fmt.Fprintf(&buf, "To: %s\r\n", to)
	fmt.Fprintf(&buf, "Subject: %s\r\n", subject)
	fmt.Fprintf(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/mixed; boundary=%s\r\n\r\n", mw.Boundary())

	// Text part
	th := make(textproto.MIMEHeader)
	th.Set("Content-Type", "text/plain; charset=utf-8")
	tw, err := mw.CreatePart(th)
	if err != nil {
		return nil, err
	}
	tw.Write([]byte(body))

	// Attachment part (optional)
	if len(attachment) > 0 && attachmentName != "" {
		ah := make(textproto.MIMEHeader)
		ah.Set("Content-Type", "application/octet-stream")
		ah.Set("Content-Transfer-Encoding", "base64")
		ah.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(attachmentName)))
		aw, err := mw.CreatePart(ah)
		if err != nil {
			return nil, err
		}
		enc := base64.NewEncoder(base64.StdEncoding, aw)
		enc.Write(attachment)
		enc.Close()
	}

	mw.Close()
	return buf.Bytes(), nil
}

// sendMail sends the message via SMTP, using STARTTLS when cfg.UseTLS is true.
func sendMail(to string, msg []byte) error {
	addr := fmt.Sprintf("%s:%d", cfg.SMTPServer, cfg.SMTPPort)
	auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.SMTPServer)

	if !cfg.UseTLS {
		return smtp.SendMail(addr, auth, cfg.FromAddress, []string{to}, msg)
	}

	// Manual STARTTLS dial (required for port 587)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	c, err := smtp.NewClient(conn, cfg.SMTPServer)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	defer c.Close()

	tlsCfg := &tls.Config{ServerName: cfg.SMTPServer}
	if err = c.StartTLS(tlsCfg); err != nil {
		return fmt.Errorf("starttls: %w", err)
	}
	if err = c.Auth(auth); err != nil {
		return fmt.Errorf("auth: %w", err)
	}
	if err = c.Mail(cfg.FromAddress); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	if err = c.Rcpt(to); err != nil {
		return fmt.Errorf("rcpt to: %w", err)
	}
	wc, err := c.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	if _, err = io.Copy(wc, bytes.NewReader(msg)); err != nil {
		return fmt.Errorf("write msg: %w", err)
	}
	if err = wc.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func sendEmailHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(EmailResponse{false, "method not allowed"})
		return
	}

	// Parse multipart form (max 10 MB)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		// Fall back to URL-encoded form (no file upload)
		if err2 := r.ParseForm(); err2 != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(EmailResponse{false, "could not parse request body"})
			return
		}
	}

	subject := r.FormValue("subject")
	recipient := r.FormValue("recipient")
	body := r.FormValue("body")

	if subject == "" || recipient == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(EmailResponse{false, "subject and recipient are required"})
		return
	}

	// Optional file attachment
	var attachBytes []byte
	var attachName string
	if r.MultipartForm != nil {
		if fhs := r.MultipartForm.File["file"]; len(fhs) > 0 {
			fh := fhs[0]
			f, err := fh.Open()
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(EmailResponse{false, "could not open uploaded file"})
				return
			}
			defer f.Close()
			attachBytes, err = io.ReadAll(f)
			if err != nil {
				w.WriteHeader(http.StatusInternalServerError)
				json.NewEncoder(w).Encode(EmailResponse{false, "could not read uploaded file"})
				return
			}
			attachName = fh.Filename
		}
	}

	msg, err := buildMessage(cfg.FromAddress, recipient, subject, body, attachName, attachBytes)
	if err != nil {
		log.Printf("build message error: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(EmailResponse{false, "failed to build email"})
		return
	}

	if err := sendMail(recipient, msg); err != nil {
		log.Printf("send mail error: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(EmailResponse{false, fmt.Sprintf("failed to send email: %v", err)})
		return
	}

	json.NewEncoder(w).Encode(EmailResponse{true, "email sent successfully"})
}

func main() {
	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		configPath = "config.json"
	}
	if err := loadConfig(configPath); err != nil {
		log.Fatalf("load config: %v", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "6245"
	}

	http.HandleFunc("/send-email", sendEmailHandler)
	log.Printf("Email API listening on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("server: %v", err)
	}
}
