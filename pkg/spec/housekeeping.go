package spec

import "fmt"

// Housekeeping is workspace.housekeeping: a daily ceiling on the model work
// the platform does around conversations on its own (RFC 0019): naming
// sessions, memory and conversation notes, history summaries and the
// approval agent's decisions. The workspace's spend and token limits hold
// it too. At the ceiling each job does without its model: a session keeps
// its first-message title, no note is written, history keeps its extract,
// and an approval question waits for a person. A day is a UTC day.
type Housekeeping struct {
	// DailyRuns is how many housekeeping runs a day may start, each session
	// naming one of them. Left out, DefaultHousekeepingRuns. Zero starts
	// none.
	DailyRuns *int `json:"daily_runs,omitempty"`
	// DailySpendMicros is how much they may spend a day, in micro-USD. Left
	// out, DefaultHousekeepingSpend. Zero spends nothing.
	DailySpendMicros *int64 `json:"daily_spend_micros,omitempty"`
}

// The ceiling a workspace that sets none has: 2,000 runs and $5 a day.
const (
	DefaultHousekeepingRuns  = 2000
	DefaultHousekeepingSpend = int64(5_000_000)
)

// Runs is the day's ceiling on runs, the default when left out.
func (h Housekeeping) Runs() int {
	if h.DailyRuns == nil {
		return DefaultHousekeepingRuns
	}
	return *h.DailyRuns
}

// Spend is the day's ceiling on spend in micro-USD, the default when left
// out.
func (h Housekeeping) Spend() int64 {
	if h.DailySpendMicros == nil {
		return DefaultHousekeepingSpend
	}
	return *h.DailySpendMicros
}

// check refuses a ceiling below zero.
func (h Housekeeping) check() error {
	if h.DailyRuns != nil && *h.DailyRuns < 0 {
		return fmt.Errorf("daily_runs: %d is below zero", *h.DailyRuns)
	}
	if h.DailySpendMicros != nil && *h.DailySpendMicros < 0 {
		return fmt.Errorf("daily_spend_micros: %d is below zero", *h.DailySpendMicros)
	}
	return nil
}
