package spec

import "time"

func time_hours(h int) time.Duration { return time.Duration(h) * time.Hour }

// End is the horizon's exclusive end.
func (h Horizon) End() time.Time { return h.Start.Add(time_hours(h.Hours)) }

// Buckets returns the start of every hourly bucket in the horizon.
func (h Horizon) Buckets() []time.Time {
	out := make([]time.Time, h.Hours)
	for i := range out {
		out[i] = h.Start.Add(time.Duration(i) * time.Hour)
	}
	return out
}

// Overlap is the fraction of the hour starting at t that lies inside the
// window, 0..1.
func (w Window) Overlap(t time.Time) float64 {
	lo, hi := t, t.Add(time.Hour)
	if w.Start.After(lo) {
		lo = w.Start
	}
	if w.End.Before(hi) {
		hi = w.End
	}
	if !hi.After(lo) {
		return 0
	}
	return hi.Sub(lo).Hours()
}
