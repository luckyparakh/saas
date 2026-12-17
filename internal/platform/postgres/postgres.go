package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Takes ctx, url and service name and return pool and error. Pool is better than single conn, as our service will servr many request
// at once.
func Open(ctx context.Context, url, service string) (*pgxpool.Pool, error) {
	// parseConfig will check URL and parse error with that if any
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// no need to return any explicit error, pgx gives enough text to debug
		return nil, fmt.Errorf("database URL: %w", err)
	}

	cfg.MaxConns = 8                                           // set it to some value, if left unset pgx pick number = numCPU
	cfg.MaxConnIdleTime = 5 * time.Minute                      // Close idle connection after 5 mins
	cfg.MaxConnLifetime = 30 * time.Minute                     // Renew every connection after 30min, even busy one after it become idle or come back to pool. Saves from long lived conn problem, as con lives long it get more memory etc.
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second            // New conn should connect DB in 3 secs
	cfg.ConnConfig.RuntimeParams["application_name"] = service // Attach name of service with each conn in pg_stat_activity table. Helpful in debugging which service has what conn and its details
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"           //makes every service agree on how times are shown and which day it is

	// Create pool but never check connection of it to DB, hence use Ping
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}

	// Ping the pool
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: %w", err)
	}
	return pool, nil
}
