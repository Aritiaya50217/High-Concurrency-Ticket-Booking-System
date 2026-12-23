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
}
