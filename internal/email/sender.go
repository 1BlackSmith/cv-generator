package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
)

type Sender struct {
	settings config.EmailConfig
}

func New(settings config.EmailConfig) *Sender {
	return &Sender{settings: settings}
}

func (s *Sender) SendVerification(ctx context.Context, recipient, token string) error {
	if s.settings.SMTPAddress == "" {
		return errors.New("SMTP_ADDRESS is not configured")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	from, err := mail.ParseAddress(s.settings.From)
	if err != nil {
		return fmt.Errorf("parse EMAIL_FROM: %w", err)
	}
	verificationURL := strings.TrimRight(s.settings.PublicBaseURL, "/") + "/#verify-email=" + url.QueryEscape(token)
	message := []byte(strings.Join([]string{
		"From: " + s.settings.From,
		"To: " + recipient,
		"Subject: Confirm your Folio email",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"",
		"Подтвердите email для аккаунта Folio:",
		verificationURL,
		"",
		"Если вы не регистрировались в Folio, проигнорируйте это письмо.",
	}, "\r\n"))
	host, _, err := net.SplitHostPort(s.settings.SMTPAddress)
	if err != nil {
		return fmt.Errorf("parse SMTP_ADDRESS: %w", err)
	}
	connection, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", s.settings.SMTPAddress)
	if err != nil {
		return fmt.Errorf("connect to SMTP: %w", err)
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(10 * time.Second))
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return fmt.Errorf("initialize SMTP: %w", err)
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("start SMTP TLS: %w", err)
		}
	}
	if s.settings.SMTPUsername != "" {
		if err := client.Auth(smtp.PlainAuth("", s.settings.SMTPUsername, s.settings.SMTPPassword, host)); err != nil {
			return fmt.Errorf("authenticate SMTP: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(recipient); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("open SMTP message: %w", err)
	}
	if _, err := writer.Write(message); err != nil {
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish SMTP message: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("close SMTP session: %w", err)
	}
	return nil
}
