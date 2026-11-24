package notify

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"
)

// SMTPConfig is the email channel. Empty host means the channel is off.
type SMTPConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
	To       string
}

func (c SMTPConfig) Enabled() bool {
	return c.Host != "" && c.From != "" && c.To != ""
}

func (c SMTPConfig) Name() string { return "email" }

// Send delivers one message. The password is used only as SMTP auth and is not written into the body.
func (c SMTPConfig) Send(ctx context.Context, subject, body string) error {
	_ = ctx
	if !c.Enabled() {
		return fmt.Errorf("smtp not configured")
	}
	port := c.Port
	if port == "" {
		port = "587"
	}
	addr := c.Host + ":" + port
	msg := []byte("From: " + c.From + "\r\nTo: " + c.To + "\r\nSubject: " + subject + "\r\n\r\n" + body)
	var auth smtp.Auth
	if c.Username != "" {
		auth = smtp.PlainAuth("", c.Username, c.Password, c.Host)
	}
	if c.Password != "" && strings.Contains(body, c.Password) {
		return fmt.Errorf("refusing to send a body that contains the smtp password")
	}
	return smtp.SendMail(addr, auth, c.From, []string{c.To}, msg)
}
