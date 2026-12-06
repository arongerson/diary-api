package notification

import "context"

type EmailMessage struct {
	To      string
	Subject string
	Body    string
}

type EmailSender interface {
	Send(
		ctx context.Context,
		message EmailMessage,
	) error
}
