package worker

import (
	"context"
	"log"
	"time"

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
	events, err := w.repo.ClaimUnpublished(ctx, 100)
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
			if releaseErr := w.repo.Release(ctx, event.ID); releaseErr != nil {
				log.Printf(
					"outbox release failed: event_id=%d error=%v",
					event.ID,
					releaseErr,
				)
			}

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

func (w *OutboxWorker) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if err := w.Process(ctx); err != nil {
				log.Printf("outbox worker process failed: %v", err)
			}
		}
	}

}
