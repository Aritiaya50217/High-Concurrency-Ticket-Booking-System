package repository

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/aggregate"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/entity"
	domainRepo "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/valueobject"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/database/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type eventRepository struct {
	db *gorm.DB
}

func NewEventRepository(db *gorm.DB) domainRepo.EventRepository {
	return &eventRepository{db: db}
}

func (r *eventRepository) Create(ctx context.Context, event *aggregate.Event) error {
	eventModel := model.EventModel{Name: event.Name}

	for _, seat := range event.Seats {
		eventModel.Seats = append(eventModel.Seats, model.SeatModel{
			SeatNumber: seat.SeatNumber,
			Status:     string(seat.Status),
			Version:    seat.Version,
		})
	}
	if err := r.db.WithContext(ctx).Create(&eventModel).Error; err != nil {
		return err
	}

	event.ID = eventModel.ID

	return nil

}

func (r *eventRepository) Transaction(ctx context.Context, fn func(repo domainRepo.EventRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &eventRepository{db: tx}
		return fn(txRepo)
	})
}

func (r *eventRepository) FindByID(ctx context.Context, id uint) (*aggregate.Event, error) {
	var eventModel model.EventModel

	if err := r.db.WithContext(ctx).Preload("Seats").First(&eventModel, id).Error; err != nil {
		return nil, err
	}

	event := &aggregate.Event{
		ID:          eventModel.ID,
		Name:        eventModel.Name,
		IsCancelled: eventModel.IsCancelled,
	}

	for _, seat := range eventModel.Seats {
		event.Seats = append(event.Seats, &entity.Seat{
			ID:         seat.ID,
			EventID:    seat.EventID,
			SeatNumber: seat.SeatNumber,
			Status:     valueobject.SeatStatus(seat.Status),
			Version:    seat.Version,
		})
	}

	return event, nil
}

func (r *eventRepository) Update(ctx context.Context, event *aggregate.Event) error {
	for _, seat := range event.Seats {
		log.Printf(
			"[UPDATE] id=%d event=%d seat=%s status=%s version=%d",
			seat.ID,
			seat.EventID,
			seat.SeatNumber,
			seat.Status,
			seat.Version,
		)

		if seat.ID == 0 {
			if err := r.db.WithContext(ctx).Create(&model.SeatModel{
				EventID:    event.ID,
				SeatNumber: seat.SeatNumber,
				Status:     string(seat.Status),
				Version:    seat.Version,
			}).Error; err != nil {
				return err
			}
			continue
		}

		log.Println("update seat:", seat.ID, seat.Status, seat.Version)

		result := r.db.WithContext(ctx).Model(&model.SeatModel{}).Where("id = ? and version = ?", seat.ID, seat.Version).
			Updates(map[string]interface{}{
				"status":  string(seat.Status),
				"version": seat.Version + 1},
			)
		if result.Error != nil {
			return result.Error
		}

		log.Println("rows affected:", result.RowsAffected)

		if result.RowsAffected == 0 {
			return errors.New("seat updated by another transaction")
		}

		seat.Version++
	}
	return nil
}

func (r *eventRepository) FindByIDForUpdate(ctx context.Context, eventID uint) (*aggregate.Event, error) {
	var eventModel model.EventModel

	err := r.db.
		WithContext(ctx).
		Clauses(clause.Locking{
			Strength: "UPDATE",
		}).
		Preload("Seats", func(db *gorm.DB) *gorm.DB {
			return db.Clauses(clause.Locking{
				Strength: "UPDATE",
			})
		}).
		First(&eventModel, eventID).
		Error

	if err != nil {
		return nil, err
	}

	event := &aggregate.Event{
		ID:          eventModel.ID,
		Name:        eventModel.Name,
		IsCancelled: eventModel.IsCancelled,
	}

	for _, seat := range eventModel.Seats {

		log.Println(
			"loaded seat:",
			"id=", seat.ID,
			"status=", seat.Status,
			"version=", seat.Version,
		)

		event.Seats = append(event.Seats, &entity.Seat{
			ID:         seat.ID,
			EventID:    seat.EventID,
			SeatNumber: seat.SeatNumber,
			Status:     valueobject.SeatStatus(seat.Status),
			Version:    seat.Version,
		})
	}

	return event, nil
}

func (r *eventRepository) UpdateSeat(ctx context.Context, seat *entity.Seat) error {
	result := r.db.WithContext(ctx).Model(&model.SeatModel{}).Where("id = ? AND version = ?", seat.ID, seat.Version).
		Updates(map[string]interface{}{
			"status":  string(seat.Status),
			"version": seat.Version + 1,
		})

	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return errors.New("seat updated by another transaction")
	}
	seat.Version++

	return nil
}

func (r *eventRepository) FindSeatByIDForUpdate(ctx context.Context, eventID, seatID uint) (*entity.Seat, error) {
	var seatModel model.SeatModel
	err := r.db.WithContext(ctx).Clauses(clause.Locking{
		Strength: "UPDATE",
	}).
		Where("id = ? AND event_id = ?", seatID, eventID).
		First(&seatModel).Error

	if err != nil {
		return nil, err
	}

	seat := &entity.Seat{
		ID:         seatModel.ID,
		EventID:    seatModel.EventID,
		SeatNumber: seatModel.SeatNumber,
		Status:     valueobject.SeatStatus(seatModel.Status),
		Version:    seatModel.Version,
	}
	return seat, nil
}

func (r *eventRepository) FindEventByID(ctx context.Context, eventID uint) (*aggregate.Event, error) {
	var eventModel model.EventModel
	if err := r.db.WithContext(ctx).First(&eventModel, eventID).Error; err != nil {
		return nil, err
	}

	return &aggregate.Event{
		ID:          eventModel.ID,
		Name:        eventModel.Name,
		IsCancelled: eventModel.IsCancelled,
	}, nil
}

func (r *eventRepository) CreateOutbox(ctx context.Context, event *domainRepo.OutboxEvent) error {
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

func (r *eventRepository) GetUnpublished(ctx context.Context, limit int) ([]*domainRepo.OutboxEvent, error) {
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

func (r *eventRepository) MarkPublished(ctx context.Context, id uint) error {
	now := time.Now()

	return r.db.WithContext(ctx).Model(&model.OutboxModel{}).Where("id = ? AND published = ?", id, false).
		Updates(map[string]interface{}{
			"published":    true,
			"published_at": now,
		}).Error
}
