package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/v9"
)

var ErrStockNotEnough = errors.New("stock not enough")

// reserveScript checks and takes seats in one atomic step, so concurrent buyers can never oversell.
// The key counts seats SOLD and the quota is an argument, so an organizer changing the quota needs
// no Redis update: the next reservation simply compares against the new quota.
// Returns -2: key missing (not seeded yet), -1: not enough seats, otherwise the new sold count.
var reserveScript = redis.NewScript(`
local sold = redis.call('GET', KEYS[1])
if not sold then return -2 end
if tonumber(sold) + tonumber(ARGV[1]) > tonumber(ARGV[2]) then return -1 end
return redis.call('INCRBY', KEYS[1], ARGV[1])
`)

type StockStore struct{ rdb *redis.Client }

func NewStockStore(rdb *redis.Client) *StockStore { return &StockStore{rdb: rdb} }

func soldKey(eventID string) string { return "sold:" + eventID }

// Reserve takes qty seats out of quota. The first reservation for an event seeds the sold counter
// from seed() (quota - remaining on the event service).
// shortcut: re-seeding after a Redis data loss trusts that number, which lags in-flight orders; keep AOF on.
func (s *StockStore) Reserve(ctx context.Context, eventID string, qty, quota int, seed func(context.Context) (int, error)) error {
	key := soldKey(eventID)
	for range 2 {
		res, err := reserveScript.Run(ctx, s.rdb, []string{key}, qty, quota).Int()
		if err != nil {
			return fmt.Errorf("reserve stock: %w", err)
		}
		switch res {
		case -2:
			sold, err := seed(ctx)
			if err != nil {
				return fmt.Errorf("seed stock: %w", err)
			}
			if err := s.rdb.SetNX(ctx, key, sold, 0).Err(); err != nil {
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
	if err := s.rdb.DecrBy(ctx, soldKey(eventID), int64(qty)).Err(); err != nil {
		return fmt.Errorf("release stock: %w", err)
	}
	return nil
}
