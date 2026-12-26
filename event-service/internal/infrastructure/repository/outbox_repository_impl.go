package repository

import (
	"context"
	"time"

	domainRepo "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

	result := r.db.WithContext(ctx).Model(&model.OutboxModel{}).Where("id = ? AND published = ? AND processing = ?", id, false, true).Updates(map[string]interface{}{
		"published":     true,
		"processing":    false,
		"processing_at": nil,
		"published_at":  now,
	})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *outboxRepository) Release(ctx context.Context, id uint) error {
	result := r.db.WithContext(ctx).Model(&model.OutboxModel{}).Where("id = ? AND processing = ?", id, true).
		Updates(map[string]interface{}{
			"processing":    false,
			"processing_at": nil,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *outboxRepository) ClaimUnpublished(ctx context.Context, limit int) ([]*domainRepo.OutboxEvent, error) {
	var models []model.OutboxModel

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		staleBefore := time.Now().Add(-5 * time.Minute)

		err := tx.Clauses(clause.Locking{
			Strength: "UPDATE",
			Options:  "SKIP LOCKED",
		}).
			Where(
				"published = ? AND (processing = ? OR processing_at < ?)",
				false,
				false,
				staleBefore,
			).
			Order("id ASC").
			Limit(limit).
			Find(&models).Error

		if err != nil {
			return err
		}

		if len(models) == 0 {
			return nil
		}

		ids := make([]uint, 0, len(models))

		for _, item := range models {
			ids = append(ids, item.ID)
		}

		return tx.Model(&model.OutboxModel{}).
			Where("id IN ?", ids).
			Updates(map[string]interface{}{
				"processing":    true,
				"processing_at": time.Now(),
			}).Error
	})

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
