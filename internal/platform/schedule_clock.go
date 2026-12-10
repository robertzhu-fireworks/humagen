package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/urmzd/humagen-sdk/orchestration/connector"
	"github.com/urmzd/humagen-sdk/orchestration/connectors/cron"
)

// scheduleClock is the trigger that fires schedules, each in its own time
// zone. The SDK's cron connector reads every expression in one zone, so the
// clock keeps one connector for each zone its schedules name and drives them
// all from one read of the store a tick (Schedules.due). It composes the
// connector rather than doing its arithmetic again: an occurrence's id, the
// catch-up bound and never looking back are the connector's own.
//
// It is registered under the connector's name, so it runs where the
// connector ran: once a deployment, on the leader. A zone's connector is made
// when a schedule first names the zone and dropped once none does, and one
// Ingest's connectors end with it. So a schedule that moves to another zone
// is seen there for the first time and starts from now, as an edited one
// does, and a new term of leadership starts every schedule from now, as a
// restart does.
type scheduleClock struct {
	store    *Schedules
	log      *slog.Logger
	interval time.Duration
	// now is the time the connectors read, the test's own in a test.
	now func() time.Time

	mu        sync.Mutex
	ingesting bool
}

var _ connector.Trigger = (*scheduleClock)(nil)

func newScheduleClock(store *Schedules, log *slog.Logger) *scheduleClock {
	if log == nil {
		log = slog.Default()
	}
	return &scheduleClock{store: store, log: log, interval: cron.DefaultInterval, now: time.Now}
}

// Name is the cron connector's: the clock is the trigger of cron://.
func (c *scheduleClock) Name() string { return cron.Name }

// Ingest fires schedules until ctx ends, and then answers ctx's error, as the
// connector's own Ingest does. One Ingest runs at a time.
func (c *scheduleClock) Ingest(ctx context.Context, publish connector.Publish) error {
	if publish == nil {
		return errors.New("platform: schedule clock: Ingest needs a publish function")
	}
	c.mu.Lock()
	if c.ingesting {
		c.mu.Unlock()
		return errors.New("platform: schedule clock: already ingesting")
	}
	c.ingesting = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.ingesting = false
		c.mu.Unlock()
	}()

	run := c.begin(ctx, publish)
	defer run.end()
	tick := time.NewTicker(c.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			// A broken schedule or a store that cannot be read now must not
			// stop the others, and the next tick is a second away.
			if err := run.tick(ctx); err != nil && ctx.Err() == nil {
				c.log.Error("platform: schedule clock: tick failed", "error", err)
			}
		}
	}
}

// clockRun is one Ingest's connectors, one for each zone.
type clockRun struct {
	clock   *scheduleClock
	ctx     context.Context
	publish connector.Publish
	zones   map[string]*clockZone
	wg      sync.WaitGroup
}

// clockZone is one zone's connector and the schedules it is shown this tick.
// It is the connector's store: the connector reads it inside Tick, on the
// goroutine that ticks it.
type clockZone struct {
	conn   *cron.Connector
	shown  []cron.Schedule
	cancel context.CancelFunc
}

func (z *clockZone) Schedules(context.Context) ([]cron.Schedule, error) { return z.shown, nil }

func (c *scheduleClock) begin(ctx context.Context, publish connector.Publish) *clockRun {
	return &clockRun{clock: c, ctx: ctx, publish: publish, zones: map[string]*clockZone{}}
}

// end stops every zone's connector and waits for it.
func (r *clockRun) end() {
	for zone, z := range r.zones {
		z.cancel()
		delete(r.zones, zone)
	}
	r.wg.Wait()
}

// tick reads the store once and ticks each zone's connector with that
// zone's schedules. A zone whose connector is not ingesting yet is ticked
// from the next tick on: the first tick that shows it a schedule only notes
// where the schedule starts.
func (r *clockRun) tick(ctx context.Context) error {
	due, err := r.clock.store.due()
	if err != nil {
		return fmt.Errorf("platform: schedule clock: read schedules: %w", err)
	}
	byZone := map[string][]cron.Schedule{}
	for _, d := range due {
		byZone[d.Zone] = append(byZone[d.Zone], d.Schedule)
	}
	for zone, z := range r.zones {
		if _, named := byZone[zone]; !named {
			z.cancel()
			delete(r.zones, zone)
		}
	}
	var errs []error
	for zone, shown := range byZone {
		z := r.zones[zone]
		if z == nil {
			if z, err = r.open(zone); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		z.shown = shown
		if !z.conn.Ingesting() {
			continue
		}
		if err := z.conn.Tick(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// open starts a zone's connector. A zone this server cannot read, which a
// check on another server let through, is read as UTC and said so.
func (r *clockRun) open(zone string) (*clockZone, error) {
	loc, err := time.LoadLocation(zone)
	if err != nil {
		r.clock.log.Error("platform: schedule clock: this server cannot read a time zone, so its schedules run in UTC", "zone", zone, "error", err)
		loc = time.UTC
	}
	z := &clockZone{}
	conn, err := cron.New(cron.Config{Store: z, Interval: -1, Location: loc, Now: r.clock.now, Log: r.clock.log})
	if err != nil {
		return nil, fmt.Errorf("platform: schedule clock: %s: %w", zone, err)
	}
	ctx, cancel := context.WithCancel(r.ctx)
	z.conn, z.cancel = conn, cancel
	r.wg.Go(func() {
		// Ingest ends with its context's error when the zone is dropped or
		// the clock stops; with no interval it only holds the channel the
		// ticks it is driven through are sent on.
		_ = conn.Ingest(ctx, r.publish)
	})
	r.zones[zone] = z
	return z, nil
}
