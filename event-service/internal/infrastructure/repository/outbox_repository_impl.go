package repository

import (
	"context"

	domainRepo "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/database/model"
	"gorm.io/gorm"
)

type outboxRepository struct {
	db *gorm.DB
}

func NewOutboxRepository(db *gorm.DB) domainRepo.OutboxRepository {
	return &outboxRepository{db: db}
}

func (r *outboxRepository) Create(ctx context.Context, event *domainRepo.OutboxEvent) error {
	outboxModel := model.OutboxModel{
		EventID:   event.EventID,
		EventType: event.EventType,
		Payload:   event.Payload,
		Published: false,
	}

	if err := r.db.WithContext(ctx).Create(&outboxModel).Error; err != nil {
		return err
	}

	event.ID = outboxModel.ID
	return nil
}
