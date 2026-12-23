package repository

import (
	"context"
	"time"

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

func (r *outboxRepository) GetUnpublished(ctx context.Context, limit int) ([]*domainRepo.OutboxEvent, error) {
	var models []model.OutboxModel

	err := r.db.WithContext(ctx).Where("published = ?", false).Order("id ASC").Limit(limit).Find(&models).Error
	if err != nil {
		return nil, err
	}

	events := make([]*domainRepo.OutboxEvent, 0, len(models))

	for _, item := range models {
		events = append(events, &domainRepo.OutboxEvent{
			ID:        item.ID,
			EventID:   item.EventID,
			EventType: item.EventType,
			Payload:   item.Payload,
		})
	}

	return events, nil
}

func (r *outboxRepository) MarkPublished(ctx context.Context, id uint) error {
	now := time.Now()

	result := r.db.WithContext(ctx).Model(&model.OutboxModel{}).Where("id = ? AND published = ? ", id, false).Updates(map[string]interface{}{
		"published":    true,
		"published_at": now,
	})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
