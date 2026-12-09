package notification

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type SMTPSender struct {
	host     string
	port     int
	from     string
	mode     string
	username string
	password string
}

func NewSMTPSender(
	host string,
	port int,
	from string,
) (*SMTPSender, error) {

	return NewSecureSMTPSender(host, port, from, "none", "", "")
}

func NewSecureSMTPSender(host string, port int, from, mode, username, password string) (*SMTPSender, error) {
	if mode != "none" && mode != "starttls" && mode != "implicit" {
		return nil, fmt.Errorf("invalid SMTP_TLS_MODE")
	}
	if (username == "") != (password == "") {
		return nil, fmt.Errorf("SMTP credentials must be supplied together")
	}
	if mode == "none" && username != "" {
		return nil, fmt.Errorf("SMTP authentication requires TLS")
	}
	if strings.TrimSpace(host) == "" {
		return nil, fmt.Errorf("SMTP host is required")
	}

	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("invalid SMTP port")
	}

	if !validEmailAddress(from) {
		return nil, fmt.Errorf("invalid SMTP sender")
	}

	return &SMTPSender{
		host: host,
		port: port,
		from: from,
		mode: mode, username: username, password: password,
	}, nil
}

func (s *SMTPSender) Send(
	ctx context.Context,
	message EmailMessage,
) error {

	if !validEmailAddress(message.To) {
		return fmt.Errorf("invalid email recipient")
	}

	if strings.ContainsAny(message.Subject, "\r\n") {
		return fmt.Errorf("invalid email subject")
	}

	address := net.JoinHostPort(
		s.host,
		strconv.Itoa(s.port),
	)

	ctx, cancel := context.WithTimeout(
		ctx,
		10*time.Second,
	)

	defer cancel()

	dialer := net.Dialer{}

	conn, err := dialer.DialContext(
		ctx,
		"tcp",
		address,
	)

	if err != nil {
		return fmt.Errorf("connect SMTP: %w", err)
	}

	defer conn.Close()

	deadline, _ := ctx.Deadline()

	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}

	rawConn := conn
	stop := context.AfterFunc(ctx, func() {
		_ = rawConn.Close()
	})

	defer stop()

	tlsConfig := &tls.Config{ServerName: s.host, MinVersion: tls.VersionTLS12}
	if s.mode == "implicit" {
		secured := tls.Client(conn, tlsConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			return fmt.Errorf("SMTP TLS handshake: %w", err)
		}
		conn = secured
	}
	client, err := smtp.NewClient(
		conn,
		s.host,
	)

	if err != nil {
		return err
	}

	defer client.Close()
	if s.mode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP server does not support required STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	}
	if s.username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.username, s.password, s.host)); err != nil {
			return fmt.Errorf("SMTP authentication failed")
		}
	}

	if err := client.Mail(s.from); err != nil {
		return err
	}

	if err := client.Rcpt(message.To); err != nil {
		return err
	}

	writer, err := client.Data()

	if err != nil {
		return err
	}

	body := strings.ReplaceAll(
		message.Body,
		"\r\n",
		"\n",
	)

	body = strings.ReplaceAll(body, "\n", "\r\n")

	content := fmt.Sprintf(
		"From: %s\r\n"+
			"To: %s\r\n"+
			"Subject: %s\r\n"+
			"MIME-Version: 1.0\r\n"+
			"Content-Type: text/plain; charset=UTF-8\r\n"+
			"\r\n%s\r\n",
		s.from,
		message.To,
		message.Subject,
		body,
	)

	if _, err := writer.Write(
		[]byte(content),
	); err != nil {

		_ = writer.Close()
		return err
	}

	if err := writer.Close(); err != nil {
		return err
	}

	return client.Quit()
}

func validEmailAddress(value string) bool {

	if strings.ContainsAny(value, "\r\n") {
		return false
	}

	address, err := mail.ParseAddress(value)

	return err == nil && address.Address == value
}
