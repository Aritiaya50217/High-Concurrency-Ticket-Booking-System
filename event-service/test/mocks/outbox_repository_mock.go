package mocks

import (
	"context"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
	"github.com/stretchr/testify/mock"
)

type MockOutboxRepository struct {
	mock.Mock
}

func (m *MockOutboxRepository) Create(ctx context.Context, event *repository.OutboxEvent) error {
	args := m.Called(ctx, event)
	return args.Error(0)
}

func (m *MockOutboxRepository) ClaimUnpublished(ctx context.Context, limit int) ([]*repository.OutboxEvent, error) {
	args := m.Called(ctx, limit)

	var events []*repository.OutboxEvent

	if args.Get(0) != nil {
		events = args.Get(0).([]*repository.OutboxEvent)
	}

	return events, args.Error(1)
}

func (m *MockOutboxRepository) MarkPublished(ctx context.Context, id uint) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockOutboxRepository) Release(ctx context.Context, id uint) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}
