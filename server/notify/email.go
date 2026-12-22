package notify

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/config"
)

func (n *Notifier) email(ctx context.Context, notifications config.NotificationOptions, to []string, message Message) error {
	options := notifications.Email
	if options.Server == "" {
		return errors.New("email is not configured")
	}
	from, err := mail.ParseAddress(options.From)
	if err != nil {
		return errors.New("the sender address is not valid")
	}
	host, _, err := net.SplitHostPort(options.Server)
	if err != nil {
		return errors.New("the address of the mail server is not valid")
	}
	if err := n.deliver(ctx, options, host, from.Address, to, compose(from, to, message.Title, text(notifications, message))); err != nil {
		return fmt.Errorf("the email can't be sent: %w", err)
	}
	return nil
}

func (n *Notifier) deliver(ctx context.Context, options config.EmailOptions, host, from string, to []string, content []byte) error {
	connection, err := (&net.Dialer{}).DialContext(ctx, "tcp", options.Server)
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err := connection.SetDeadline(deadline); err != nil {
			return err
		}
	}
	security := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if options.Security == config.EmailTLS {
		connection = tls.Client(connection, security)
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return err
	}
	if options.Security == config.EmailStartTLS {
		if err := client.StartTLS(security); err != nil {
			return err
		}
	}
	if options.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", options.Username, options.Password, host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, address := range to {
		if err := client.Rcpt(address); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(content); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func compose(from *mail.Address, to []string, subject, text string) []byte {
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	_, domain, _ := strings.Cut(from.Address, "@")
	var content strings.Builder
	for _, header := range [][2]string{
		{"From", from.String()},
		{"To", strings.Join(to, ", ")},
		// This also encodes line breaks, which could add headers.
		{"Subject", mime.QEncoding.Encode("utf-8", subject)},
		{"Date", time.Now().Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(random) + "@" + domain + ">"},
		{"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		content.WriteString(header[0] + ": " + header[1] + "\r\n")
	}
	content.WriteString("\r\n")
	body := quotedprintable.NewWriter(&content)
	_, _ = body.Write([]byte(strings.ReplaceAll(text, "\n", "\r\n")))
	_ = body.Close()
	return []byte(content.String())
}
