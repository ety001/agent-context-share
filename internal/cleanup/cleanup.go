// Package cleanup periodically deletes expired shares and stale rate-limit
// counters from the database.
package cleanup

import (
	"context"
	"log/slog"
	"time"

	"github.com/ety001/agent-context-share/internal/store"
)

// Sweeper is the data capability the cleanup loop depends on.
type Sweeper interface {
	Sweep(ctx context.Context) (store.SweepResult, error)
}

// Loop runs the sweeper at a fixed interval until its context is cancelled.
type Loop struct {
	sweeper  Sweeper
	interval time.Duration
	log      *slog.Logger
}

// New builds a cleanup loop; interval must be positive (the config loader
// enforces that for ACS_CLEANUP_INTERVAL).
func New(log *slog.Logger, sweeper Sweeper, interval time.Duration) *Loop {
	if log == nil {
		log = slog.Default()
	}
	return &Loop{sweeper: sweeper, interval: interval, log: log}
}

// Run sweeps once immediately and then once per interval. It returns when
// ctx is cancelled; a failing sweep is logged and retried on the next tick.
func (l *Loop) Run(ctx context.Context) {
	l.sweep(ctx)
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			l.log.Info("cleanup loop stopped")
			return
		case <-ticker.C:
			l.sweep(ctx)
		}
	}
}

// sweep runs one pass and logs the outcome.
func (l *Loop) sweep(ctx context.Context) {
	sweepCtx, cancel := context.WithTimeout(ctx, l.interval)
	defer cancel()
	res, err := l.sweeper.Sweep(sweepCtx)
	if err != nil {
		l.log.Warn("cleanup sweep failed", slog.String("error", err.Error()))
		return
	}
	l.log.Debug("cleanup sweep",
		slog.Int64("shares_deleted", res.Shares),
		slog.Int64("ip_hourly_deleted", res.IPHourly),
		slog.Int64("daily_deleted", res.Daily),
	)
}
