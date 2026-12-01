// Package truth is the oracle's record: what every party tried, when (UTC),
// and what happened. The emulator is the oracle (AGENTS.md); the generator
// writes the same records analytically. docs/bundle.md is the file format.
package truth

import (
	"bufio"
	"encoding/json"
	"io"
	"time"
)

// Outcomes.
const (
	OutcomeOK        = "ok"
	OutcomeFailed    = "failed"    // every attempt failed and the party gave up
	OutcomeRecovered = "recovered" // failed here, completed through the party's fallback
	OutcomeDropped   = "dropped"   // level 1+: never sent, because the emulator's pool was saturated (ADR 0006)
)

// Record is one JSONL line. At level 0 a record aggregates the intents of
// one party for one product in one hour (Count > 1, no Actor); from level 1
// each record is one intent (Count 1, Actor set). Value is in the metric's
// units: minor currency units for value metrics, requests for counts.
type Record struct {
	T time.Time `json:"t"` // level 0: the hour bucket; level 1+: when the intent was planned
	// Sent is when a level-1+ intent's first attempt actually left. It
	// differs from T by the emulator's lateness; absent at level 0 and for a
	// dropped intent.
	Sent     *time.Time `json:"sent,omitempty"`
	Party    string     `json:"party"`
	Actor    string     `json:"actor,omitempty"`
	Kind     string     `json:"kind"` // the product
	Metric   string     `json:"metric"`
	Count    int        `json:"count"`
	Value    float64    `json:"value"`
	Outcome  string     `json:"outcome"`
	Attempts int        `json:"attempts"` // total attempts made for these intents, retries included
	GaveUp   bool       `json:"gave_up,omitempty"`
	Incident string     `json:"incident,omitempty"`
}

// Write writes records as JSONL in the order given.
func Write(w io.Writer, recs []Record) error {
	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	for i := range recs {
		if err := enc.Encode(&recs[i]); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// Read reads a JSONL truth log.
func Read(r io.Reader) ([]Record, error) {
	var out []Record
	dec := json.NewDecoder(r)
	for dec.More() {
		var rec Record
		if err := dec.Decode(&rec); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

// UnitSummary is one party's truth for one incident and product.
type UnitSummary struct {
	Party     string  `json:"party"`
	Depth     int     `json:"depth"`
	Product   string  `json:"product"`
	Metric    string  `json:"metric"`
	Intended  float64 `json:"intended_value"`  // value the party tried to move inside the window
	Lost      float64 `json:"lost_value"`      // value that failed and was not recovered
	Recovered float64 `json:"recovered_value"` // value that failed here and completed through a fallback
	Attempts  int     `json:"attempts"`
	Failed    int     `json:"failed"` // intents given up on
}

// DepthTotal is the per-depth roll-up.
type DepthTotal struct {
	Depth    int                `json:"depth"`
	Parties  int                `json:"parties"`
	Affected int                `json:"affected_parties"` // parties with any loss
	Lost     map[string]float64 `json:"lost_value"`       // by metric
}

// Summary is truth/<incident>.summary.json: what blast-radius scores itself
// against without replaying the log.
type Summary struct {
	Incident   string             `json:"incident"`
	Title      string             `json:"title"`
	Window     [2]time.Time       `json:"window"`
	TimeMode   string             `json:"time_mode"`
	Impairment map[string]float64 `json:"impairment"` // system reference -> fraction of its requests failing
	ByDepth    []DepthTotal       `json:"by_depth"`
	Units      []UnitSummary      `json:"units"`
}
