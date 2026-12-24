package repository

import "context"

type OutboxEvent struct {
	ID        uint
	EventID   string
	EventType string
	Payload   string
}

type OutboxRepository interface {
	Create(ctx context.Context, event *OutboxEvent) error
	ClaimUnpublished(ctx context.Context, limit int) ([]*OutboxEvent, error)
	MarkPublished(ctx context.Context, id uint) error
	Release(ctx context.Context, id uint) error
}
