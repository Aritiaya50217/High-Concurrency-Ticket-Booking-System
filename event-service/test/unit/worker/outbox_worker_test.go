package worker_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/worker"
	"github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/test/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestOutboxWorker_Process_Success(t *testing.T) {
	repo := new(mocks.MockOutboxRepository)
	producer := new(mocks.MockEventProducer)

	events := []*repository.OutboxEvent{
		{
			ID:        1,
			EventID:   "event-1",
			EventType: "seat.reserved",
			Payload:   `{"seat_id":1}`,
		},
	}

	repo.On("ClaimUnpublished", mock.Anything, 100).Return(events, nil)
	producer.On("Publish", mock.Anything, "seat.reserved", []byte(`{"seat_id":1}`)).Return(nil)
	repo.On("MarkPublished", mock.Anything, uint(1)).Return(nil)

	w := worker.NewOutboxWorker(repo, producer)

	err := w.Process(context.Background())

	require.NoError(t, err)

	repo.AssertExpectations(t)
	producer.AssertExpectations(t)
}

func TestOutboxWorker_Process_PublishFailed(t *testing.T) {
	repo := new(mocks.MockOutboxRepository)
	producer := new(mocks.MockEventProducer)

	events := []*repository.OutboxEvent{
		{
			ID:        1,
			EventID:   "event-1",
			EventType: "seat.reserved",
			Payload:   `{"seat_id":1}`,
		},
	}

	repo.On("ClaimUnpublished", mock.Anything, 100).Return(events, nil)

	producer.On("Publish", mock.Anything, "seat.reserved", []byte(`{"seat_id":1}`)).Return(errors.New("kafka unavailable"))

	repo.On("Release", mock.Anything, uint(1)).Return(nil)
	
	w := worker.NewOutboxWorker(repo, producer)

	err := w.Process(context.Background())

	require.NoError(t, err)

	producer.AssertExpectations(t)

	repo.AssertNotCalled(t, "MarkPublished", mock.Anything, mock.Anything)
}

func TestOutboxWorker_Process_GetUnpublishedFailed(t *testing.T) {
	repo := new(mocks.MockOutboxRepository)
	producer := new(mocks.MockEventProducer)

	repo.On("ClaimUnpublished", mock.Anything, 100).Return(nil, errors.New("database unavailable"))

	w := worker.NewOutboxWorker(repo, producer)

	err := w.Process(context.Background())

	require.Error(t, err)

	producer.AssertNotCalled(t, "Publish")

}

func TestOutboxWorker_Run(t *testing.T) {
	repo := new(mocks.MockOutboxRepository)
	producer := new(mocks.MockEventProducer)

	repo.On("ClaimUnpublished", mock.Anything, 100).Return([]*repository.OutboxEvent{}, nil)
	w := worker.NewOutboxWorker(repo, producer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})

	go func() {
		w.Run(ctx, 10*time.Millisecond)
		close(done)
	}()

	time.Sleep(30 * time.Millisecond)

	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}

	repo.AssertExpectations(t)

}
