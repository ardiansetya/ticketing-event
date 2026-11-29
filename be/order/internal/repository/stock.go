package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
)

var ErrStockNotEnough = errors.New("stock not enough")

// reserveScript checks and decrements in one atomic step, so concurrent buyers can never oversell.
// -2: key missing (not seeded yet), -1: not enough, otherwise the remaining stock.
var reserveScript = redis.NewScript(`
local v = redis.call('GET', KEYS[1])
if not v then return -2 end
if tonumber(v) < tonumber(ARGV[1]) then return -1 end
return redis.call('DECRBY', KEYS[1], ARGV[1])
`)

type StockStore struct{ rdb *redis.Client }

func NewStockStore(rdb *redis.Client) *StockStore { return &StockStore{rdb: rdb} }

func stockKey(eventID string) string { return "stock:" + eventID }

// Reserve takes qty seats. The first reservation for an event seeds the counter from seed()
// (the event service's remaining). shortcut: re-seeding after a Redis data loss trusts that number, which lags in-flight orders; keep AOF on.
func (s *StockStore) Reserve(ctx context.Context, eventID string, qty int, seed func(context.Context) (int, error)) error {
	key := stockKey(eventID)
	for range 2 {
		res, err := reserveScript.Run(ctx, s.rdb, []string{key}, qty).Int()
		if err != nil {
			return fmt.Errorf("reserve stock: %w", err)
		}
		switch res {
		case -2:
			initial, err := seed(ctx)
			if err != nil {
				return fmt.Errorf("seed stock: %w", err)
			}
			if err := s.rdb.SetNX(ctx, key, initial, 0).Err(); err != nil {
				return fmt.Errorf("seed stock: %w", err)
			}
		case -1:
			return ErrStockNotEnough
		default:
			return nil
		}
	}
	return ErrStockNotEnough
}

func (s *StockStore) Release(ctx context.Context, eventID string, qty int) error {
	if err := s.rdb.IncrBy(ctx, stockKey(eventID), int64(qty)).Err(); err != nil {
		return fmt.Errorf("release stock: %w", err)
	}
	return nil
}
