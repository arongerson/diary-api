package service

import (
	"context"
	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/platform/notification"
	"log/slog"
	"time"
)

func securityNotice(ctx context.Context, sender notification.EmailSender, user *domain.User, event string) {
	if sender == nil || user == nil || !user.EmailVerified {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := sender.Send(ctx, notification.EmailMessage{To: user.Email, Subject: "Diary - Security notification", Body: "A security event occurred on your account: " + event + ".\n\nIf you did not authorize this action, secure your account and contact support."}); err != nil {
		slog.Warn("security notification delivery failed", "userID", user.ID, "event", event)
	}
}
