package worker_test

import (
	"context"
	"testing"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/config"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/database"
	infraRepo "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/infrastructure/repository"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/worker"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/test/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestOutboxWorker_process_Integration(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	// clean previous test data.
	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	outboxRepo := infraRepo.NewOutboxRepository(db)
	producer := new(mocks.MockEventProducer)

	outboxEvent := &repository.OutboxEvent{
		EventID:   "integration-event-1",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	err = outboxRepo.Create(context.Background(), outboxEvent)
	require.NoError(t, err)

	require.NotZero(t, outboxEvent.ID)

	producer.On("Publish", mock.Anything, "seat.reserved", []byte(`{"seat_id":1}`)).Return(nil)

	w := worker.NewOutboxWorker(outboxRepo, producer)

	err = w.Process(context.Background())
	require.NoError(t, err)

	var result struct {
		Published   bool
		PublishedAt *string
	}

	err = db.Table("outbox_events").Select("published", "published_at").Where("id = ?", outboxEvent.ID).Scan(&result).Error

	require.NoError(t, err)
	t.Logf(
		"outbox result: id=%d published=%v published_at=%v",
		outboxEvent.ID,
		result.Published,
		result.PublishedAt,
	)

	require.True(t, result.Published)
	require.NotNil(t, result.PublishedAt)

	producer.AssertExpectations(t)
}
