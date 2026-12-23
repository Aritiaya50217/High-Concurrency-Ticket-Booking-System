package repository

import (
	"context"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/aggregate"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/entity"
)

type EventRepository interface {
	Create(ctx context.Context, event *aggregate.Event) error
	Update(ctx context.Context, event *aggregate.Event) error
	UpdateSeat(ctx context.Context, seat *entity.Seat) error

	FindByIDForUpdate(ctx context.Context, eventID uint) (*aggregate.Event, error)
	FindByID(ctx context.Context, id uint) (*aggregate.Event, error)
	FindSeatByIDForUpdate(ctx context.Context, eventID, seatID uint) (*entity.Seat, error)
	FindEventByID(ctx context.Context, eventID uint) (*aggregate.Event, error)

	CreateOutbox(ctx context.Context, event *OutboxEvent) error

	Transaction(ctx context.Context, fn func(repo EventRepository) error) error
}
