package mocks

import (
	"context"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/entity"
	"github.com/stretchr/testify/mock"
)

type MockEventProducer struct {
	mock.Mock
}

func (m *MockEventProducer) Publish(ctx context.Context, topic string, message []byte) error {
	args := m.Called(ctx, topic, message)
	return args.Error(0)
}

func (m *MockEventProducer) FindByIDForUpdate(ctx context.Context, eventID, seatID uint) (*entity.Seat, error) {
	args := m.Called(ctx, eventID, seatID)

	var seat *entity.Seat

	if args.Get(0) != nil {
		seat = args.Get(0).(*entity.Seat)
	}

	return seat, args.Error(1)

}
