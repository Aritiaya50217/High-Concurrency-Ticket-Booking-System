package worker

import (
	"context"
	"log"

	domainRepo "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/event-service/internal/domain/repository"
)

type OutboxWorker struct {
	repo     domainRepo.OutboxRepository
	producer domainRepo.EventProducerRepository
}

func NewOutboxWorker(repo domainRepo.OutboxRepository, producer domainRepo.EventProducerRepository) *OutboxWorker {
	return &OutboxWorker{repo: repo, producer: producer}
}

func (w *OutboxWorker) Process(ctx context.Context) error {
	events, err := w.repo.GetUnpublished(ctx, 100)
	if err != nil {
		return err
	}

	for _, event := range events {
		err := w.producer.Publish(ctx, event.EventType, []byte(event.Payload))
		if err != nil {
			log.Printf(
				"outbox publish failed: event_id=%d error=%v",
				event.ID,
				err)
			continue
		}
		if err := w.repo.MarkPublished(ctx, event.ID); err != nil {
			log.Printf(
				"outbox mark published failed: event_id=%d error=%v",
				event.ID,
				err,
			)
			continue
		}
	}
	return nil
}
