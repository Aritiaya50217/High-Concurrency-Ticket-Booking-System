package worker_test

import (
	"context"
	"sync"
	"testing"
	"time"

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

func TestOutboxRepository_ClaimUnpublished_Concurrent(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	repo1 := infraRepo.NewOutboxRepository(db)
	repo2 := infraRepo.NewOutboxRepository(db)

	event := &repository.OutboxEvent{
		EventID:   "concurrent-claim-test",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	require.NoError(t, repo1.Create(context.Background(), event))

	var wg sync.WaitGroup
	results := make(chan []*repository.OutboxEvent, 2)
	errors := make(chan error, 2)

	wg.Add(2)

	go func() {
		defer wg.Done()

		events, err := repo1.ClaimUnpublished(context.Background(), 1)
		if err != nil {
			errors <- err
			return
		}

		results <- events
	}()

	go func() {
		defer wg.Done()

		events, err := repo2.ClaimUnpublished(context.Background(), 1)
		if err != nil {
			errors <- err
			return
		}

		results <- events
	}()

	wg.Wait()

	close(results)
	close(errors)

	for err := range errors {
		require.NoError(t, err)
	}

	totalClaimed := 0

	for events := range results {
		totalClaimed += len(events)
	}

	require.Equal(t, 1, totalClaimed)
}

func TestOutboxRepository_ClaimUnpublished_SetsProcessingAt(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	repo := infraRepo.NewOutboxRepository(db)

	event := &repository.OutboxEvent{
		EventID:   "processing-at-test",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	require.NoError(t, repo.Create(context.Background(), event))

	beforeClaim := time.Now()

	events, err := repo.ClaimUnpublished(context.Background(), 1)
	require.NoError(t, err)

	afterClaim := time.Now()

	require.Len(t, events, 1)
	require.Equal(t, event.ID, events[0].ID)

	var result struct {
		Processing   bool
		ProcessingAt *time.Time
	}

	err = db.Table("outbox_events").Select("processing", "processing_at").
		Where("id = ?", event.ID).Scan(&result).Error

	require.NoError(t, err)
	require.True(t, result.Processing)
	require.NotNil(t, result.ProcessingAt)

	require.False(t, result.ProcessingAt.Before(beforeClaim))
	require.False(t, result.ProcessingAt.After(afterClaim))
}

func TestOutboxRepository_ClaimUnpublished_RecoversStaleProcessing(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	repo := infraRepo.NewOutboxRepository(db)

	event := &repository.OutboxEvent{
		EventID:   "stale-processing-test",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	require.NoError(t, repo.Create(context.Background(), event))

	staleTime := time.Now().Add(-10 * time.Minute)

	result := db.Model(&struct{}{}).
		Table("outbox_events").
		Where("id = ?", event.ID).
		Updates(map[string]interface{}{
			"processing":    true,
			"processing_at": staleTime,
		})

	require.NoError(t, result.Error)
	require.Equal(t, int64(1), result.RowsAffected)

	events, err := repo.ClaimUnpublished(context.Background(), 1)
	require.NoError(t, err)

	require.Len(t, events, 1)
	require.Equal(t, event.ID, events[0].ID)

	var state struct {
		Processing   bool
		ProcessingAt *time.Time
	}

	err = db.Table("outbox_events").
		Select("processing", "processing_at").
		Where("id = ?", event.ID).
		Scan(&state).Error

	require.NoError(t, err)
	require.True(t, state.Processing)
	require.NotNil(t, state.ProcessingAt)
	require.True(t, state.ProcessingAt.After(staleTime))
}

func TestOutboxRepository_Release_ClearsProcessingAt(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	repo := infraRepo.NewOutboxRepository(db)

	event := &repository.OutboxEvent{
		EventID:   "release-processing-at-test",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	require.NoError(t, repo.Create(context.Background(), event))

	processingTime := time.Now().Add(-1 * time.Minute)

	result := db.Table("outbox_events").
		Where("id = ?", event.ID).
		Updates(map[string]interface{}{
			"processing":    true,
			"processing_at": processingTime,
		})

	require.NoError(t, result.Error)
	require.Equal(t, int64(1), result.RowsAffected)

	err = repo.Release(context.Background(), event.ID)

	require.NoError(t, err)

	var state struct {
		Processing   bool
		ProcessingAt *time.Time
	}

	err = db.Table("outbox_events").
		Select("processing", "processing_at").
		Where("id = ?", event.ID).
		Scan(&state).Error

	require.NoError(t, err)

	t.Logf(
		"release result: processing=%v processing_at=%v",
		state.Processing,
		state.ProcessingAt,
	)

	require.False(t, state.Processing)
	require.Nil(t, state.ProcessingAt)
}

func TestOutboxRepository_MarkPublished_ClearProcessingAt(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	repo := infraRepo.NewOutboxRepository(db)

	event := &repository.OutboxEvent{
		EventID:   "mark-published-processing-at-test",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	require.NoError(t, repo.Create(context.Background(), event))

	processingTime := time.Now().Add(-1 * time.Minute)

	result := db.Table("outbox_events").
		Where("id = ?", event.ID).
		Updates(map[string]interface{}{
			"processing":    true,
			"processing_at": processingTime,
		})

	require.NoError(t, result.Error)
	require.Equal(t, int64(1), result.RowsAffected)

	err = repo.MarkPublished(context.Background(), event.ID)
	require.NoError(t, err)

	var state struct {
		Published    bool
		Processing   bool
		ProcessingAt *time.Time
		PublishedAt  *time.Time
	}

	err = db.Table("outbox_events").
		Select(
			"published",
			"processing",
			"processing_at",
			"published_at",
		).
		Where("id = ?", event.ID).
		Scan(&state).Error

	require.NoError(t, err)

	t.Logf(
		"mark published result: published=%v processing=%v processing_at=%v published_at=%v",
		state.Published,
		state.Processing,
		state.ProcessingAt,
		state.PublishedAt,
	)

	require.True(t, state.Published)
	require.False(t, state.Processing)
	require.Nil(t, state.ProcessingAt)
	require.NotNil(t, state.PublishedAt)
}

func TestOutboxRepository_ClaimUnpublished_DoesNotRecoverRecentProcessing(t *testing.T) {
	cfg := &config.Config{}

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5433
	cfg.Database.User = "admin"
	cfg.Database.Password = "password123!"
	cfg.Database.Name = "event_db"
	cfg.Database.SSLMode = "disable"

	db, err := database.NewPostgresDB(cfg)
	require.NoError(t, err)

	require.NoError(t, db.Exec("DELETE FROM outbox_events").Error)

	repo := infraRepo.NewOutboxRepository(db)

	event := &repository.OutboxEvent{
		EventID:   "recent-processing-test",
		EventType: "seat.reserved",
		Payload:   `{"seat_id":1}`,
	}

	require.NoError(t, repo.Create(context.Background(), event))

	recentTime := time.Now().Add(-1 * time.Minute)

	result := db.Table("outbox_events").
		Where("id = ?", event.ID).
		Updates(map[string]interface{}{
			"processing":    true,
			"processing_at": recentTime,
		})

	require.NoError(t, result.Error)
	require.Equal(t, int64(1), result.RowsAffected)

	events, err := repo.ClaimUnpublished(context.Background(), 1)
	require.NoError(t, err)

	require.Len(t, events, 0)

	var state struct {
		Published    bool
		Processing   bool
		ProcessingAt *time.Time
	}

	err = db.Table("outbox_events").
		Select("published", "processing", "processing_at").
		Where("id = ?", event.ID).
		Scan(&state).Error

	require.NoError(t, err)

	require.False(t, state.Published)
	require.True(t, state.Processing)
	require.NotNil(t, state.ProcessingAt)
}
