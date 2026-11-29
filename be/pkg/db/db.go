// Package db runs a service's embedded golang-migrate migrations and opens GORM on the same DSN.
package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	stdlog "log"
	"os"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	gormlogger "gorm.io/gorm/logger"
)

// Open migrates `migrations` (a FS containing db/migrations/*.sql) and returns a GORM handle.
// The DSN's search_path selects the service schema, so tables and schema_migrations live there.
func Open(dsn string, migrations fs.FS) (*gorm.DB, error) {
	src, err := iofs.New(migrations, "db/migrations")
	if err != nil {
		return nil, fmt.Errorf("migration source: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, "pgx5"+strings.TrimPrefix(dsn, "postgres"))
	if err != nil {
		return nil, fmt.Errorf("migrate init: %w", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return nil, fmt.Errorf("migrate up: %w", err)
	}
	if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
		return nil, fmt.Errorf("migrate close: %v %v", srcErr, dbErr)
	}

	gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		// Not-found is an expected outcome (mapped to 404s), not a warning.
		Logger: gormlogger.New(stdlog.New(os.Stdout, "", stdlog.LstdFlags), gormlogger.Config{
			SlowThreshold: 200 * time.Millisecond, LogLevel: gormlogger.Warn, IgnoreRecordNotFoundError: true,
		}),
		NowFunc: func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("gorm open: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("gorm pool: %w", err)
	}
	// Bounded pool: 7 services x 20 stays under postgres max_connections (200 in compose) during a ticket war.
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(20)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)
	return gdb, nil
}

type processedEvent struct {
	EventID     string `gorm:"primaryKey"`
	Consumer    string `gorm:"primaryKey"`
	ProcessedAt time.Time
}

func (processedEvent) TableName() string { return "processed_events" }

// MarkProcessed records (eventID, consumer) inside tx. It returns false when the event was already
// processed, so the caller skips the business effect and acks the duplicate.
func MarkProcessed(ctx context.Context, tx *gorm.DB, eventID, consumer string) (bool, error) {
	res := tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).
		Create(&processedEvent{EventID: eventID, Consumer: consumer, ProcessedAt: time.Now().UTC()})
	if res.Error != nil {
		return false, fmt.Errorf("mark processed: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}
