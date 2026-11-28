package export

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/spec"
	"github.com/gostega/supaverse/truth"
)

// Artifacts are the organisation's own documents about the world: what an
// adopter at a real company is handed instead of registers (ADR 0008). They
// are written from the observed view, never the answer key, so every
// degradation that observed/ carries the documents carry too: a dropped edge
// is missing from the wiki, a shifted window is how the PIR and the channel
// record the time, a skewed verification date is the wiki's "last reviewed".
// The truth they hold is what an organisation itself would know after an
// incident: a reconciled total and the names of the worst-hit customers.
//
// The result maps a path under artifacts/ to its content. Every document is
// a function of the spec, the seed and the observed view, so it is
// byte-stable (ADR 0004), and every one passes the nothing-real lint.
func Artifacts(run *gen.Run, observed *Registers, obsIncidents []Incident, applied []Applied) (map[string]string, error) {
	w := run.World
	obs := w.Party(w.Observer)
	a := &artifactWriter{run: run, w: w, obs: obs, observed: observed, applied: applied, files: map[string]string{}}
	a.names = map[string]string{}
	for _, s := range observed.Services {
		a.names[s.ID] = s.Name
	}
	a.shift = 0
	for _, d := range applied {
		if d.Kind == spec.DegradeShiftIncident {
			a.shift += d.Hours
		}
	}
	a.severity()
	a.wiki()
	a.config()
	disputed := a.disputed(obsIncidents)
	for _, inc := range obsIncidents {
		a.pir(inc, inc.ID == disputed)
		a.chat(inc, inc.ID == disputed)
	}
	a.readme()
	for _, path := range sortedPaths(a.files) {
		if err := spec.LintText("artifacts/"+path, a.files[path]); err != nil {
			return nil, err
		}
	}
	return a.files, nil
}

type artifactWriter struct {
	run      *gen.Run
	w        *spec.World
	obs      *spec.Party
	observed *Registers
	applied  []Applied
	names    map[string]string // observed register id -> name
	shift    int               // total hours a shift_incident moved the recorded windows
	files    map[string]string
}

func sortedPaths(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// zone is how the organisation writes times: the offset to add to a
// timestamp in observed/ to get the clock time a document prints, and the
// label it prints beside it. With a shift_incident degradation in play the
// documents are where the mistake came from, so converting their times back
// by their own label always gives exactly the shifted window in observed/.
// Which mistake it was depends on the shift:
//
//   - minus the party's own offset: true UTC clock times were written under
//     the local label (the toy gateway's "read as local time");
//   - anything else: local clock times were written and labelled UTC (the
//     SaaS world's "recorded in British Summer Time and labelled UTC").
//
// With no shift, times are local under the party's own label.
func (a *artifactWriter) zone() (offset int, label string) {
	switch {
	case a.shift == 0:
		offset = a.obs.UTCOffsetHours
	case -a.shift == a.obs.UTCOffsetHours:
		offset = -a.shift
	default:
		offset = 0
	}
	if offset == 0 {
		return 0, "UTC"
	}
	return offset, fmt.Sprintf("UTC%+d", offset)
}

// local renders a UTC timestamp from observed/ in the organisation's zone.
func (a *artifactWriter) local(ts string) time.Time {
	t, _ := time.Parse(time.RFC3339, ts)
	off, _ := a.zone()
	return t.Add(time.Duration(off) * time.Hour)
}

func (a *artifactWriter) name(id string) string {
	if n, ok := a.names[id]; ok {
		return n
	}
	return id
}

// ── severity framework ──────────────────────────────────────────────────────

func (a *artifactWriter) severity() {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s incident severity framework\n\n", a.obs.Name)
	b.WriteString("How we rank incidents. The tier of an incident is the tier of the most\n")
	b.WriteString("critical process it affects. Tier 1 is the most critical.\n\n")
	b.WriteString("## Processes\n\n| Process | Tier | Depends on | Reference |\n| --- | ---: | --- | --- |\n")
	for _, p := range a.observed.Processes {
		deps := make([]string, len(p.DependsOn))
		for i, d := range p.DependsOn {
			deps[i] = a.name(d)
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s |\n", p.Name, p.StatedTier, strings.Join(deps, ", "), p.FrameworkReference)
	}
	if len(a.observed.StatedTiers) > 0 {
		b.WriteString("\n## Services we rank directly\n\n| Service | Tier |\n| --- | ---: |\n")
		for _, t := range a.observed.StatedTiers {
			fmt.Fprintf(&b, "| %s | %d |\n", a.name(t.ServiceID), t.StatedTier)
		}
		b.WriteString("\nServices not listed here take the tier of the processes above.\n")
	}
	a.files["severity.md"] = b.String()
}

// ── team wiki pages ─────────────────────────────────────────────────────────

func (a *artifactWriter) wiki() {
	byOwner := map[string][]ServiceRow{}
	for _, s := range a.observed.Services {
		if s.Owner != "" {
			byOwner[s.Owner] = append(byOwner[s.Owner], s)
		}
	}
	owners := make([]string, 0, len(byOwner))
	for o := range byOwner {
		owners = append(owners, o)
	}
	sort.Strings(owners)
	for _, owner := range owners {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n", owner)
		var reviewed string
		var body strings.Builder
		for _, s := range byOwner[owner] {
			fmt.Fprintf(&body, "## %s\n\nRegister id `%s`, %s.\n\n", s.Name, s.ID, s.Category)
			var deps []DependencyRow
			for _, d := range a.observed.Dependencies {
				if d.ServiceID == s.ID {
					deps = append(deps, d)
				}
			}
			if len(deps) == 0 {
				body.WriteString("Depends on nothing we know of.\n\n")
				continue
			}
			body.WriteString("Depends on:\n\n")
			for _, d := range deps {
				line := fmt.Sprintf("- %s (%s)", a.name(d.DependsOnID), strings.ReplaceAll(d.Kind, "_", " "))
				if d.ImpactFactor != nil && *d.ImpactFactor < 1 {
					line += fmt.Sprintf(": when it failed in a past incident we lost about %d%% of our traffic", int(math.Round(*d.ImpactFactor*100)))
				} else if d.ImpactFactor == nil {
					line += ": impact not measured"
				}
				body.WriteString(line + "\n")
				if reviewed == "" || d.LastVerifiedAt < reviewed {
					reviewed = d.LastVerifiedAt
				}
			}
			body.WriteString("\n")
		}
		if reviewed != "" {
			fmt.Fprintf(&b, "Last reviewed %s.\n\n", reviewed[:10])
		}
		b.WriteString(body.String())
		a.files["wiki/"+owner+".md"] = b.String()
	}
}

// ── provisioning export ─────────────────────────────────────────────────────

func (a *artifactWriter) config() {
	var b strings.Builder
	b.WriteString("customer_id,product,enabled\n")
	type row struct{ unit, product string }
	var rows []row
	for _, u := range a.run.Units {
		if u.Depth > a.w.Depth {
			continue
		}
		for _, pid := range u.Products {
			rows = append(rows, row{u.ID, pid})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].unit != rows[j].unit {
			return rows[i].unit < rows[j].unit
		}
		return rows[i].product < rows[j].product
	})
	for _, r := range rows {
		fmt.Fprintf(&b, "%s,%s,true\n", r.unit, r.product)
	}
	a.files["config/provisioning.csv"] = b.String()
}

// ── post-incident reviews and incident chat ─────────────────────────────────

// disputed picks the one incident whose end time the chat and the review
// disagree on, from its own stream so it never moves when another draw does.
func (a *artifactWriter) disputed(incs []Incident) string {
	if len(incs) == 0 {
		return ""
	}
	rs := gen.NewStream(a.run.Seed, "artifacts", "disputed-end")
	return incs[int(rs.Float64()*float64(len(incs)))].ID
}

func (a *artifactWriter) summary(id string) *truth.Summary {
	for i := range a.run.Truth {
		if a.run.Truth[i].Incident == id {
			return &a.run.Truth[i]
		}
	}
	return nil
}

// mainProduct is the observer's first product in the world's metric: the
// one its monitoring watches and its reviews are written about.
func (a *artifactWriter) mainProduct() (spec.Product, bool) {
	for _, pr := range a.obs.Products {
		if pr.Metric == a.w.Metric {
			return pr, true
		}
	}
	return spec.Product{}, false
}

// customers is what the organisation calls its customers: the population
// kind, pluralised, when exactly one population is the observer's customer,
// and "customers" otherwise.
func (a *artifactWriter) customers() string {
	kind := ""
	n := 0
	for _, p := range a.w.Populations {
		if p.CustomerOf == a.obs.ID {
			kind = p.Kind
			n++
		}
	}
	if n != 1 || kind == "" {
		return "customers"
	}
	return kind + "s"
}

// entryShare is what the organisation's monitoring saw: the per-attempt
// share of requests failing at the entry of its main product. It is the
// figure a PIR quotes and the one the register must not use (ADR 0007).
// It is computed on the world's true graph on purpose: monitoring sees the
// requests fail whether or not anyone wrote the dependency down, so a
// review of an incident behind a dropped edge is where an adopter can find
// that edge (ADR 0008).
func (a *artifactWriter) entryShare(inc Incident) float64 {
	if pr, ok := a.mainProduct(); ok {
		return gen.Impair(a.w, inc.Fault)[pr.Entry]
	}
	return 0
}

func roundSig(v float64, digits int) float64 {
	if v == 0 {
		return 0
	}
	p := math.Pow(10, float64(digits)-math.Ceil(math.Log10(math.Abs(v))))
	return math.Round(v*p) / p
}

func thousands(v float64) string {
	s := fmt.Sprintf("%.0f", v)
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	return string(out)
}

func (a *artifactWriter) what(inc Incident) string {
	target := a.name(inc.Service)
	switch inc.Fault.Kind {
	case spec.FaultDegrade:
		return target + " was degraded"
	case spec.FaultStarve:
		party, sys := spec.Ref(inc.Fault.By)
		by := a.name(ServiceID(a.w.Observer, party+"/"+sys))
		return target + " was exhausted by load from " + by
	default:
		return target + " was unavailable"
	}
}

func (a *artifactWriter) pir(inc Incident, disputed bool) {
	_, label := a.zone()
	start, end := a.local(inc.Window.Start), a.local(inc.Window.End)
	var b strings.Builder
	fmt.Fprintf(&b, "# Post-incident review: %s\n\n", inc.Title)
	fmt.Fprintf(&b, "Incident %s. All times %s.\n\n", inc.ID, label)
	b.WriteString("## Summary\n\n")
	fmt.Fprintf(&b, "On %s, between %s and %s, %s.\n\n", start.Format("Monday 2 January 2006"), start.Format("15:04"), end.Format("15:04"), a.what(inc))
	b.WriteString("## Impact\n\n")
	if share := a.entryShare(inc); share > 0 {
		pr, _ := a.mainProduct()
		fmt.Fprintf(&b, "Monitoring showed about %d%% of requests to %s failing at the peak.\n", int(math.Round(share*100)), a.name(ServiceID(a.w.Observer, pr.Entry)))
	}
	if s := a.summary(inc.ID); s != nil {
		lost := map[string]float64{}
		var total float64
		for _, u := range s.Units {
			if u.Metric == a.w.Metric {
				lost[u.Party] += u.Lost
				total += u.Lost
			}
		}
		if total > 0 {
			fmt.Fprintf(&b, "Reconciled afterwards, what did not complete came to about %s `%s`.\n", thousands(roundSig(total, 2)), a.w.Metric)
			ids := make([]string, 0, len(lost))
			for id := range lost {
				ids = append(ids, id)
			}
			sort.Slice(ids, func(i, j int) bool {
				if lost[ids[i]] != lost[ids[j]] {
					return lost[ids[i]] > lost[ids[j]]
				}
				return ids[i] < ids[j]
			})
			if len(ids) > 3 {
				ids = ids[:3]
			}
			fmt.Fprintf(&b, "The worst-hit %s were %s.\n", a.customers(), strings.Join(ids, ", "))
		}
	}
	b.WriteString("\n## Timeline\n\n")
	fmt.Fprintf(&b, "- %s first errors on the dashboards.\n", start.Format("15:04"))
	fmt.Fprintf(&b, "- %s incident declared.\n", start.Add(7*time.Minute).Format("15:04"))
	fmt.Fprintf(&b, "- %s recovered, per monitoring.\n", end.Format("15:04"))
	if disputed {
		fmt.Fprintf(&b, "\nThe end time is disputed: the incident channel called recovery at %s. This review uses the monitoring time.\n", end.Add(10*time.Minute).Format("15:04"))
	}
	b.WriteString("\n## Follow-ups\n\n- Review the dependency map for the services involved.\n")
	a.files["pirs/"+inc.ID+".md"] = b.String()
}

func hourPhrase(t time.Time) string {
	h := t.Hour()
	if t.Minute() >= 45 {
		h = (h + 1) % 24
	}
	suffix := "am"
	if h >= 12 {
		suffix = "pm"
	}
	h12 := h % 12
	if h12 == 0 {
		h12 = 12
	}
	return fmt.Sprintf("about %d%s", h12, suffix)
}

func (a *artifactWriter) chat(inc Incident, disputed bool) {
	start, end := a.local(inc.Window.Start), a.local(inc.Window.End)
	recovered := end
	if disputed {
		recovered = end.Add(10 * time.Minute)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Incident channel: %s\n\n", inc.Title)
	fmt.Fprintf(&b, "%s  on-call: alerts firing on %s since %s\n", start.Add(2*time.Minute).Format("15:04"), a.name(inc.Service), hourPhrase(start))
	product := "the service"
	if pr, ok := a.mainProduct(); ok && pr.Name != "" {
		product = pr.Name
	}
	fmt.Fprintf(&b, "%s  support: %s reporting errors in %s\n", start.Add(5*time.Minute).Format("15:04"), a.customers(), product)
	fmt.Fprintf(&b, "%s  on-call: declaring an incident\n", start.Add(7*time.Minute).Format("15:04"))
	fmt.Fprintf(&b, "%s  on-call: looks recovered, watching\n", recovered.Format("15:04"))
	a.files["chat/"+inc.ID+".md"] = b.String()
}

func (a *artifactWriter) readme() {
	var b strings.Builder
	fmt.Fprintf(&b, "# Where things are at %s\n\n", a.obs.Name)
	b.WriteString("What a new engineer is pointed at in their first week.\n\n")
	b.WriteString("- `severity.md`: the incident severity framework.\n")
	b.WriteString("- `wiki/`: one page per team, with the services it owns and what they depend on.\n")
	b.WriteString("- `pirs/`: post-incident reviews, one per incident.\n")
	b.WriteString("- `chat/`: the incident channel for each incident.\n")
	b.WriteString("- `config/provisioning.csv`: which customers are enabled for which products.\n\n")
	b.WriteString("Some of this is out of date. Nobody is sure which parts.\n")
	a.files["README.md"] = b.String()
}
