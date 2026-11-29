package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"tiketku/order/internal/repository"
	"tiketku/pkg/broker"
	"tiketku/pkg/events"
)

const relayBatch = 100

// RunRelay publishes outbox rows until ctx ends. A row is marked published only after the broker
// confirms it, so a crash or RabbitMQ outage re-sends it later (consumers dedupe by event_id).
func (s *OrderService) RunRelay(ctx context.Context, pub *broker.Publisher, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for {
			n, err := s.relayOnce(ctx, pub)
			if err != nil {
				s.log.WarnContext(ctx, "outbox relay", "err", err)
			}
			if err != nil || n < relayBatch {
				break
			}
		}
	}
}

func (s *OrderService) relayOnce(ctx context.Context, pub *broker.Publisher) (int, error) {
	var published int
	var publishErr error
	err := s.repo.Transaction(ctx, func(_ *gorm.DB, repo *repository.OrderRepository) error {
		rows, err := repo.LockUnpublished(ctx, relayBatch)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			var env events.Envelope
			if err := json.Unmarshal([]byte(row.Payload), &env); err != nil {
				return fmt.Errorf("outbox %s: %w", row.ID, err)
			}
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			publishErr = pub.Publish(pctx, row.EventType, env)
			cancel()
			if publishErr != nil {
				break // keep order: later rows wait for this one
			}
			ids = append(ids, row.ID)
		}
		published = len(ids)
		if published == 0 {
			return nil
		}
		return repo.MarkPublished(ctx, ids)
	})
	if err != nil {
		return 0, err
	}
	return published, publishErr
}
