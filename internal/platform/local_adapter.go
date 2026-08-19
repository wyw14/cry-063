package platform

import (
	"context"
	"example.com/cry063/offlinepack/internal/domain"
	"time"
)

type LocalDownloadAdapter struct {
	Delay   time.Duration
	Corrupt bool
}

func (a LocalDownloadAdapter) Download(ctx context.Context, version domain.PackageVersion) (string, error) {
	delay := a.Delay
	if delay <= 0 {
		delay = time.Millisecond
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-timer.C:
	}
	if a.Corrupt {
		return domain.Digest(version.SHA256, "corrupt"), nil
	}
	return version.SHA256, nil
}

type LocalNotifier struct{ Messages []domain.Notification }

func (n *LocalNotifier) Send(ctx context.Context, user, topic, title, body string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	n.Messages = append(n.Messages, domain.Notification{ID: domain.Digest(user, topic, title, time.Now().String())[:18], UserID: user, Topic: topic, Title: title, Body: body, CreatedAt: time.Now().UTC()})
	return nil
}
