// Command level1 is a bounded experiment (spike/level1/README.md): one or
// two merchants from the toy world emulated at fidelity level 1, sending
// real HTTP requests at a stubbed payments API edge that fails during
// inc-0001, and compared with what the level-0 generator says the same
// merchants lost.
//
//	go run ./spike/level1 [-units m-0020,m-0026] [-workers 64] [-latency 2ms] [-policy late|drop] [-x 3600]
package main

import (
	"container/heap"
	"flag"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
	"github.com/gostega/supaverse/truth"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "level1:", err)
		os.Exit(1)
	}
}

// ── the one clock ───────────────────────────────────────────────────────────

// Clock is the scheduler's virtual clock (ADR 0006). Virtual time runs at
// x times wall time from a fixed virtual start. Nothing else in this
// program reads the wall clock.
type Clock struct {
	start time.Time // virtual
	wall0 time.Time
	x     float64
}

func newClock(start time.Time, x float64) *Clock {
	return &Clock{start: start, wall0: time.Now(), x: x}
}

func (c *Clock) Now() time.Time {
	return c.start.Add(time.Duration(float64(time.Since(c.wall0)) * c.x))
}

func (c *Clock) Wall() time.Duration { return time.Since(c.wall0) }

// SleepUntil blocks until virtual time v.
func (c *Clock) SleepUntil(v time.Time) {
	d := v.Sub(c.Now())
	if d > 0 {
		time.Sleep(time.Duration(float64(d) / c.x))
	}
}

// ── intents: data, not goroutines ───────────────────────────────────────────

type intent struct {
	id       string
	unit     string
	planned  time.Time
	fallback *spec.Fallback
	value    float64
	retries  int
}

type intentHeap []*intent

func (h intentHeap) Len() int { return len(h) }
func (h intentHeap) Less(i, j int) bool {
	if !h[i].planned.Equal(h[j].planned) {
		return h[i].planned.Before(h[j].planned)
	}
	return h[i].id < h[j].id
}
func (h intentHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *intentHeap) Push(x any)   { *h = append(*h, x.(*intent)) }
func (h *intentHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// plan turns a unit's level-0 hourly attempts into timed intents: the same
// count and value per hour as level 0 (so the projection holds by
// construction), with arrival times drawn uniformly inside the hour from a
// per-actor, per-hour stream (a Poisson process conditioned on its count).
// Intents are generated one hour at a time by the caller in a real build;
// the spike's window is small enough to plan up front.
func plan(run *gen.Run, u gen.Unit, pid, salt string, from, to int) []*intent {
	retries := run.World.Personas[u.Persona].Retries
	var out []*intent
	for b := from; b < to; b++ {
		n := u.Attempts[pid][b]
		if n == 0 {
			continue
		}
		per := u.Volume[pid][b] / float64(n)
		rs := gen.NewStream(run.Seed, "level1", salt, u.ID, "arrival", strconv.Itoa(b))
		offs := make([]float64, n)
		for i := range offs {
			offs[i] = rs.Float64()
		}
		sort.Float64s(offs)
		for i, o := range offs {
			out = append(out, &intent{
				id:       fmt.Sprintf("%s/%s/%d/%d", u.ID, pid, b, i),
				unit:     u.ID,
				planned:  run.Buckets[b].Add(time.Duration(o * float64(time.Hour))),
				value:    per,
				retries:  retries,
				fallback: u.Fallback,
			})
		}
	}
	return out
}

// ── the stubbed downstream ──────────────────────────────────────────────────

// stub is the gateway's API edge at level 1: fixed latency, and during the
// incident window it fails a request with the per-attempt probability the
// world's fault propagation gives the edge. Whether a given attempt fails
// is drawn from that attempt's own stream, so outcomes do not depend on
// goroutine scheduling or on which worker sent the request.
type stub struct {
	seed     uint64
	salt     string
	window   spec.Window
	p        float64
	latency  time.Duration
	mu       sync.Mutex
	requests int
}

func (s *stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()
	time.Sleep(s.latency)
	vt, err := time.Parse(time.RFC3339Nano, r.Header.Get("X-Virtual-Time"))
	if r.URL.Path == "/fallback" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err != nil {
		http.Error(w, "no virtual time", http.StatusBadRequest)
		return
	}
	if within(s.window, vt) && gen.NewStream(s.seed, "level1", s.salt, "stub", r.Header.Get("X-Intent"), r.Header.Get("X-Attempt")).Chance(s.p) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// ── the run ─────────────────────────────────────────────────────────────────

type result struct {
	it        *intent
	sent      time.Time // virtual, first attempt
	attempts  int
	ok        bool
	recovered bool // failed here, completed on the party's second gateway
	dropped   bool
	lateness  time.Duration // virtual: sent - planned
}

func run() error {
	worldPath := flag.String("world", "spec/worlds/toy-gateway.yaml", "world spec")
	units := flag.String("units", "m-0020,m-0026", "comma-separated unit ids to emulate")
	incID := flag.String("incident", "inc-0001", "incident whose window the stub fails in")
	pad := flag.Int("pad", 1, "hours emulated either side of the incident window")
	workers := flag.Int("workers", 64, "bounded worker pool for I/O")
	latency := flag.Duration("latency", 2*time.Millisecond, "stub latency (wall)")
	policy := flag.String("policy", "late", "when every worker is busy: late (send late, logged) or drop (logged)")
	x := flag.Float64("x", 3600, "virtual seconds per wall second")
	logPath := flag.String("log", "", "write the per-intent truth log (JSONL) here")
	salt := flag.String("salt", "", "extra stream label, to repeat the experiment on independent draws")
	noFallback := flag.Bool("no-fallback", false, "ignore parties' failover, to show the verdict against level 0 catching the disagreement")
	flag.Parse()

	w, err := spec.Load(*worldPath)
	if err != nil {
		return err
	}
	g, err := gen.Generate(w, w.Seed)
	if err != nil {
		return err
	}
	var inc *spec.Incident
	for i := range w.Incidents {
		if w.Incidents[i].ID == *incID {
			inc = &w.Incidents[i]
		}
	}
	if inc == nil {
		return fmt.Errorf("no incident %s", *incID)
	}
	obs := w.Party(w.Observer)
	var prod spec.Product
	for _, pr := range obs.Products {
		if pr.Metric == w.Metric {
			prod = pr
			break
		}
	}
	p := gen.Impair(w, inc.Fault)[prod.Entry]

	// The emulated span: whole hours around the window.
	from, to := -1, -1
	for b, t := range g.Buckets {
		if !t.Add(time.Hour).After(inc.Window.Start) {
			continue
		}
		if from < 0 {
			from = b
		}
		if t.Before(inc.Window.End) {
			to = b + 1
		}
	}
	from, to = max(0, from-*pad), min(len(g.Buckets), to+*pad)

	want := map[string]bool{}
	for _, id := range strings.Split(*units, ",") {
		want[strings.TrimSpace(id)] = true
	}
	var chosen []gen.Unit
	h := &intentHeap{}
	for _, u := range g.Units {
		if want[u.ID] {
			chosen = append(chosen, u)
			for _, it := range plan(g, u, prod.ID, *salt, from, to) {
				heap.Push(h, it)
			}
		}
	}
	if len(chosen) == 0 {
		return fmt.Errorf("none of %s in the world", *units)
	}

	// The stub, on a loopback port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	st := &stub{seed: g.Seed, salt: *salt, window: inc.Window, p: p, latency: *latency}
	srv := &http.Server{Handler: st}
	go srv.Serve(ln)
	defer srv.Close()
	url := "http://" + ln.Addr().String() + "/pay"
	fallbackURL := "http://" + ln.Addr().String() + "/fallback" // the second gateway: never impaired
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *workers}, Timeout: 10 * time.Second}

	clock := newClock(g.Buckets[from], *x)
	jobs := make(chan *intent) // unbuffered: a send succeeds only when a worker is free
	var mu sync.Mutex
	var results []result
	var wg sync.WaitGroup
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				r := result{it: it, sent: clock.Now()}
				r.lateness = r.sent.Sub(it.planned)
				for k := 0; k <= it.retries; k++ {
					r.attempts++
					req, _ := http.NewRequest(http.MethodPost, url, nil)
					req.Header.Set("X-Virtual-Time", clock.Now().UTC().Format(time.RFC3339Nano))
					req.Header.Set("X-Intent", it.id)
					req.Header.Set("X-Attempt", strconv.Itoa(k))
					resp, err := client.Do(req)
					if err == nil {
						resp.Body.Close()
						if resp.StatusCode == http.StatusOK {
							r.ok = true
							break
						}
					}
				}
				// The party's failover (spec populations[].fallback): an intent
				// that failed every attempt moves to its second gateway with
				// probability keeps, drawn from the intent's own stream. Level 0
				// keeps that share of the failing volume; this is the same
				// contract, one intent at a time.
				if !r.ok && it.fallback != nil && !*noFallback && gen.NewStream(g.Seed, "level1", *salt, "fallback", it.id).Chance(it.fallback.Keeps) {
					req, _ := http.NewRequest(http.MethodPost, fallbackURL, nil)
					if resp, err := client.Do(req); err == nil {
						resp.Body.Close()
						r.recovered = resp.StatusCode == http.StatusOK
					}
				}
				mu.Lock()
				results = append(results, r)
				mu.Unlock()
			}
		}()
	}

	// The scheduler: pop the next due intent, wait for its virtual time,
	// hand it to a free worker. Open loop: it never waits for a response.
	for h.Len() > 0 {
		it := heap.Pop(h).(*intent)
		clock.SleepUntil(it.planned)
		select {
		case jobs <- it:
		default:
			if *policy == "drop" {
				mu.Lock()
				results = append(results, result{it: it, dropped: true, sent: clock.Now()})
				mu.Unlock()
				continue
			}
			jobs <- it // send late; the lateness is recorded by the worker
		}
	}
	close(jobs)
	wg.Wait()
	wall := clock.Wall()

	sort.Slice(results, func(i, j int) bool { return results[i].it.id < results[j].it.id })
	report(g, inc, p, prod.ID, chosen, results, from, to, st.requests, wall, *x, *workers, *policy)
	if *logPath != "" {
		return writeLog(*logPath, w, inc, prod.ID, results)
	}
	return nil
}

func report(g *gen.Run, inc *spec.Incident, p float64, pid string, units []gen.Unit, results []result, from, to, requests int, wall time.Duration, x float64, workers int, policy string) {
	w := g.World
	fmt.Printf("level 1 spike: %s, %s (%s %s, per-attempt failure %.2f at the entry), hours %s to %s\n",
		w.Name, inc.ID, inc.Fault.Kind, inc.Fault.Target, p,
		g.Buckets[from].Format("2006-01-02 15:04Z"), g.Buckets[to-1].Add(time.Hour).Format("15:04Z"))
	fmt.Printf("wall %.2fs at %.0fx, %d workers, policy %s, %d HTTP requests\n\n", wall.Seconds(), x, workers, policy, requests)

	var summary *truth.Summary
	for i := range g.Truth {
		if g.Truth[i].Incident == inc.ID {
			summary = &g.Truth[i]
		}
	}
	fmt.Printf("%-7s %-15s %3s %4s | %-30s | %-30s | %s\n", "unit", "persona", "r", "fb", "level 0: intended, lost (share)", "level 1: intended, lost (share)", "z vs level 0 | formula p^(r+1)(1-keeps), z")
	for _, u := range units {
		// Projection: level 1 intends exactly what level 0 does, hour by hour.
		var l0, l1 float64
		for b := from; b < to; b++ {
			l0 += u.Volume[pid][b]
		}
		var in1, lost1, dropped, late int
		var lostV1, inV1 float64
		var maxLate time.Duration
		for _, r := range results {
			if r.it.unit != u.ID {
				continue
			}
			l1 += r.it.value
			if r.dropped {
				dropped++
				continue
			}
			if r.lateness > time.Duration(float64(time.Millisecond)*x) { // more than 1ms wall
				late++
			}
			if r.lateness > maxLate {
				maxLate = r.lateness
			}
			// Window membership by planned time, as level 0 allocates it; the
			// stub decided failure by the time each attempt was actually sent.
			if within(inc.Window, r.it.planned) {
				in1++
				inV1 += r.it.value
				if !r.ok && !r.recovered {
					lost1++
					lostV1 += r.it.value
				}
			}
		}
		var us truth.UnitSummary
		if summary != nil {
			for _, s := range summary.Units {
				if s.Party == u.ID && s.Product == pid {
					us = s
				}
			}
		}
		// The verdict is level 1 against level 0's own per-unit truth, never
		// against a closed form either engine also uses: only that can catch
		// the two engines disagreeing. The formula is shown beside it.
		retries := w.Personas[u.Persona].Retries
		keeps, fb := 0.0, "-"
		if u.Fallback != nil {
			keeps = u.Fallback.Keeps
			fb = fmt.Sprintf("%.2f", u.Fallback.Keeps)
		}
		q0 := us.Lost / us.Intended
		qf := math.Pow(p, float64(retries+1)) * (1 - keeps)
		fmt.Printf("%-7s %-15s %3d %4s | %10.0f %9.0f (%.3f) | %10.0f %9.0f (%.3f) | %+6.2f       | %.3f, %+.2f\n",
			u.ID, u.Persona, retries, fb, us.Intended, us.Lost, q0, inV1, lostV1, lostV1/inV1, zScore(lost1, in1, q0), qf, zScore(lost1, in1, qf))
		fmt.Printf("        projection: level 0 intends %.0f over the span, level 1 %.0f (diff %.6f)\n", l0, l1, l1-l0)
		fmt.Printf("        late %d, dropped %d, max lateness %s virtual\n", late, dropped, maxLate.Round(time.Second))
	}
	fmt.Println("\nz: level 1's lost-intent count against a binomial at the given share, over the intents planned inside the window.")
}

func writeLog(path string, w *spec.World, inc *spec.Incident, pid string, results []result) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	recs := make([]truth.Record, 0, len(results))
	for _, r := range results {
		// t is when the intent was planned and attributes it to an incident,
		// as level 0 does; sent is when its first attempt actually left, so a
		// late run is visible in the log itself (docs/bundle.md).
		rec := truth.Record{T: r.it.planned, Party: r.it.unit, Actor: r.it.unit + "/0", Kind: pid, Metric: w.Metric,
			Count: 1, Value: r.it.value, Attempts: r.attempts, Outcome: truth.OutcomeOK}
		switch {
		case r.dropped:
			rec.Outcome = truth.OutcomeDropped
		case r.recovered:
			rec.Outcome = truth.OutcomeRecovered
		case !r.ok:
			rec.Outcome, rec.GaveUp = truth.OutcomeFailed, true
		}
		if !r.dropped {
			sent := r.sent
			rec.Sent = &sent
		}
		if within(inc.Window, r.it.planned) {
			rec.Incident = inc.ID
		}
		recs = append(recs, rec)
	}
	return truth.Write(f, recs)
}

// within reports whether t is in the window, end exclusive.
func within(w spec.Window, t time.Time) bool { return !t.Before(w.Start) && t.Before(w.End) }

// zScore is the lost-intent count against a binomial at share q over n.
func zScore(lost, n int, q float64) float64 {
	sd := math.Sqrt(float64(n) * q * (1 - q))
	if sd == 0 {
		return math.NaN()
	}
	return (float64(lost) - float64(n)*q) / sd
}
