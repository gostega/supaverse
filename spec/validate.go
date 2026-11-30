package spec

import (
	"errors"
	"fmt"
	"net/netip"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// sortedKeys gives a map's keys in order, so check output is the same from
// run to run.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// idPattern is blast-radius's id pattern (schema/services.schema.json); ids
// leave this repo in registers, so they obey the consumer's rule from the
// start.
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

var dependencyKinds = map[string]bool{"service_call": true, "auth": true, "data": true, "shared_infrastructure": true}
var faultKinds = map[string]bool{FaultStop: true, FaultDegrade: true, FaultStarve: true}
var degradationKinds = map[string]bool{
	DegradeDropEdges: true, DegradeProvisionedOnly: true, DegradeSkewVerified: true,
	DegradeWrongScope: true, DegradeShiftIncident: true, DegradeImpactUnknown: true,
}
var systemCategories = map[string]bool{
	"application": true, "api": true, "worker": true, "datastore": true, "queue": true,
	"infrastructure": true, "third_party": true, "unknown": true,
}

// Validate checks a normalised world and returns every problem it finds,
// joined, so a spec author fixes them in one pass (netlab's `compile --check`
// does the same).
func (w *World) Validate() error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if w.Version != 1 {
		bad("version: must be 1, got %d", w.Version)
	}
	if !idPattern.MatchString(w.Name) {
		bad("name: %q must match %s", w.Name, idPattern)
	}
	if w.Horizon.Start.IsZero() {
		bad("horizon.start: required")
	} else if w.Horizon.Start.Location().String() != "UTC" {
		bad("horizon.start: must be UTC (write it with a Z)")
	}
	if w.Horizon.Hours <= 0 {
		bad("horizon.hours: must be positive")
	}
	if bh := w.Horizon.BucketHours; bh != 0 {
		if 24%bh != 0 || bh < 1 {
			bad("horizon.bucket_hours: %d must divide a day (1, 2, 3, 4, 6, 8, 12 or 24)", bh)
		} else {
			if w.Horizon.Hours%bh != 0 {
				bad("horizon.bucket_hours: %d does not divide horizon.hours %d", bh, w.Horizon.Hours)
			}
			if st := w.Horizon.Start; !st.IsZero() && (st.Hour()%bh != 0 || st.Minute() != 0 || st.Second() != 0) {
				bad("horizon.start: must fall on a %d-hour bucket boundary", bh)
			}
		}
	}
	if w.Metric == "" {
		bad("metric: required")
	}
	if w.Depth != 1 {
		bad("depth: only 1 is supported until consumers exist as parties (level 2)")
	}
	if w.Fidelity.Default < LevelStatistical || w.Fidelity.Default > LevelInternals {
		bad("fidelity.default: %d is not a level 0..4", w.Fidelity.Default)
	}

	ix := w.Index()
	seenParty := map[string]bool{}
	for _, p := range w.Parties {
		if !idPattern.MatchString(p.ID) {
			bad("party %q: id must match %s", p.ID, idPattern)
		}
		if seenParty[p.ID] {
			bad("party %q: duplicate id", p.ID)
		}
		seenParty[p.ID] = true
		if p.Kind == "" {
			bad("party %q: kind required", p.ID)
		}
		if p.UTCOffsetHours < -12 || p.UTCOffsetHours > 14 {
			bad("party %q: utc_offset_hours %d not in -12..14", p.ID, p.UTCOffsetHours)
		}
		seenSys := map[string]bool{}
		for _, s := range p.Systems {
			if !idPattern.MatchString(s.ID) {
				bad("party %q: system %q: id must match %s", p.ID, s.ID, idPattern)
			}
			if seenSys[s.ID] {
				bad("party %q: system %q: duplicate id", p.ID, s.ID)
			}
			seenSys[s.ID] = true
			if !systemCategories[s.Category] {
				bad("party %q: system %q: category %q unknown", p.ID, s.ID, s.Category)
			}
			if s.Host != "" && !testHost.MatchString(s.Host) {
				bad("party %q: system %q: host %q must be a name under the reserved .test domain; nothing real in a spec", p.ID, s.ID, s.Host)
			}
			if s.Address != "" && !privateAddress(s.Address) {
				bad("party %q: system %q: address %q must be a private (RFC 1918) or documentation (RFC 5737) IPv4 address; nothing real in a spec", p.ID, s.ID, s.Address)
			}
			if r := s.Rule; r != nil {
				if r.DownAt <= 0 || r.DownAt > 1 {
					bad("party %q: system %q: rule.down_at %v not in (0,1]", p.ID, s.ID, r.DownAt)
				}
				if r.DegradedAt != nil && (*r.DegradedAt <= 0 || *r.DegradedAt >= r.DownAt) {
					bad("party %q: system %q: rule.degraded_at %v must be in (0, down_at)", p.ID, s.ID, *r.DegradedAt)
				}
			}
			if s.ExpectEvery < 0 {
				bad("party %q: system %q: expect_every must be a positive number of seconds", p.ID, s.ID)
			}
		}
		for _, d := range p.Dependencies {
			if _, ok := ix.Systems[d.From]; !ok {
				bad("party %q: dependency from %q: no such system", p.ID, d.From)
			} else if ix.SystemParty[d.From] != p.ID {
				bad("party %q: dependency from %q: a party declares only its own systems' dependencies", p.ID, d.From)
			}
			if _, ok := ix.Systems[d.On]; !ok {
				bad("party %q: dependency on %q: no such system", p.ID, d.On)
			}
			if d.From == d.On {
				bad("party %q: dependency %q on itself", p.ID, d.From)
			}
			if !dependencyKinds[d.Kind] {
				bad("party %q: dependency %s -> %s: kind %q unknown", p.ID, d.From, d.On, d.Kind)
			}
			if d.Loss < 0 || d.Loss > 1 {
				bad("party %q: dependency %s -> %s: loss %v not in [0,1]", p.ID, d.From, d.On, d.Loss)
			}
		}
		seenProd := map[string]bool{}
		for _, pr := range p.Products {
			if !idPattern.MatchString(pr.ID) {
				bad("party %q: product %q: id must match %s", p.ID, pr.ID, idPattern)
			}
			if seenProd[pr.ID] {
				bad("party %q: product %q: duplicate id", p.ID, pr.ID)
			}
			seenProd[pr.ID] = true
			if ix.SystemParty[pr.Entry] != p.ID {
				bad("party %q: product %q: entry %q is not one of its systems", p.ID, pr.ID, pr.Entry)
			}
		}
		for _, pc := range p.Processes {
			if !idPattern.MatchString(pc.ID) {
				bad("party %q: process %q: id must match %s", p.ID, pc.ID, idPattern)
			}
			if pc.Tier < 1 {
				bad("party %q: process %q: tier must be >= 1", p.ID, pc.ID)
			}
			if len(pc.DependsOn) == 0 {
				bad("party %q: process %q: depends_on required", p.ID, pc.ID)
			}
			for _, ref := range pc.DependsOn {
				if ix.SystemParty[ref] != p.ID {
					bad("party %q: process %q: depends_on %q is not one of its systems", p.ID, pc.ID, ref)
				}
			}
		}
		for _, sys := range sortedKeys(p.StatedTiers) {
			if !seenSys[sys] {
				bad("party %q: stated_tiers: %q is not one of its systems", p.ID, sys)
			}
		}
	}

	if w.Observer == "" {
		bad("observer: required")
	} else if !seenParty[w.Observer] {
		bad("observer: %q is not a declared party", w.Observer)
	}
	for _, party := range sortedKeys(w.Fidelity.Overrides) {
		if !seenParty[party] && !w.isPopulation(party) {
			bad("fidelity.overrides: %q is neither a party nor a population", party)
		}
	}

	for _, name := range sortedKeys(w.Curves) {
		c := w.Curves[name]
		if len(c.Hourly) != 24 {
			bad("curve %q: hourly needs 24 weights, has %d", name, len(c.Hourly))
		}
		if len(c.Weekly) != 7 {
			bad("curve %q: weekly needs 7 weights, has %d", name, len(c.Weekly))
		}
		for _, v := range append(append([]float64{}, c.Hourly...), c.Weekly...) {
			if v < 0 {
				bad("curve %q: negative weight", name)
			}
		}
	}
	for _, name := range sortedKeys(w.Personas) {
		pe := w.Personas[name]
		if pe.HourlyValue.Median <= 0 || pe.HourlyValue.Sigma < 0 {
			bad("persona %q: hourly_value needs median > 0 and sigma >= 0", name)
		}
		if pe.Ticket.Median <= 0 || pe.Ticket.Sigma < 0 {
			bad("persona %q: ticket needs median > 0 and sigma >= 0", name)
		}
		if _, ok := w.Curves[pe.Curve]; !ok {
			bad("persona %q: curve %q not declared", name, pe.Curve)
		}
		if pe.Retries < 0 {
			bad("persona %q: retries must be >= 0", name)
		}
		if pe.Noise < 0 {
			bad("persona %q: noise must be >= 0", name)
		}
	}

	seenPop := map[string]bool{}
	for _, pop := range w.Populations {
		if !idPattern.MatchString(pop.ID) {
			bad("population %q: id must match %s", pop.ID, idPattern)
		}
		if seenPop[pop.ID] || seenParty[pop.ID] {
			bad("population %q: duplicate id", pop.ID)
		}
		seenPop[pop.ID] = true
		if pop.Count <= 0 {
			bad("population %q: count must be positive", pop.ID)
		}
		if !idPattern.MatchString(pop.IDPrefix + "0") {
			bad("population %q: id_prefix %q would make invalid ids", pop.ID, pop.IDPrefix)
		}
		prov := ix.Parties[pop.CustomerOf]
		if prov == nil {
			bad("population %q: customer_of %q is not a declared party", pop.ID, pop.CustomerOf)
		}
		if len(pop.Products) == 0 {
			bad("population %q: products required", pop.ID)
		}
		for _, pt := range pop.Products {
			if prov != nil {
				if _, ok := ix.Products[prov.ID+"/"+pt.ID]; !ok {
					bad("population %q: product %q is not sold by %q", pop.ID, pt.ID, prov.ID)
				}
			}
			if pt.Probability <= 0 || pt.Probability > 1 {
				bad("population %q: product %q: probability %v not in (0,1]", pop.ID, pt.ID, pt.Probability)
			}
		}
		if len(pop.Personas) == 0 {
			bad("population %q: personas required", pop.ID)
		}
		total := 0.0
		for _, wp := range pop.Personas {
			if _, ok := w.Personas[wp.Persona]; !ok {
				bad("population %q: persona %q not declared", pop.ID, wp.Persona)
			}
			if wp.Weight <= 0 {
				bad("population %q: persona %q: weight must be positive", pop.ID, wp.Persona)
			}
			total += wp.Weight
		}
		ptotal := 0.0
		for _, fb := range pop.Fallback {
			if fb.Probability <= 0 || fb.Probability > 1 {
				bad("population %q: fallback probability %v not in (0,1]", pop.ID, fb.Probability)
			}
			if fb.Keeps <= 0 || fb.Keeps > 1 {
				bad("population %q: fallback keeps %v not in (0,1]", pop.ID, fb.Keeps)
			}
			ptotal += fb.Probability
		}
		if ptotal > 1 {
			bad("population %q: fallback probabilities sum to %v > 1", pop.ID, ptotal)
		}
	}

	seenInc := map[string]bool{}
	for _, inc := range w.Incidents {
		if !idPattern.MatchString(inc.ID) {
			bad("incident %q: id must match %s", inc.ID, idPattern)
		}
		if seenInc[inc.ID] {
			bad("incident %q: duplicate id", inc.ID)
		}
		seenInc[inc.ID] = true
		if !faultKinds[inc.Fault.Kind] {
			bad("incident %q: fault kind %q unknown", inc.ID, inc.Fault.Kind)
		}
		if _, ok := ix.Systems[inc.Fault.Target]; !ok {
			bad("incident %q: fault target %q: no such system", inc.ID, inc.Fault.Target)
		}
		if inc.Fault.Kind == FaultDegrade {
			if inc.Fault.Severity <= 0 || inc.Fault.Severity > 1 {
				bad("incident %q: severity %v not in (0,1]", inc.ID, inc.Fault.Severity)
			}
		} else if inc.Fault.Severity != 0 {
			bad("incident %q: severity is only for degrade; a %s is total", inc.ID, inc.Fault.Kind)
		}
		if inc.Fault.Kind == FaultStarve {
			if _, ok := ix.Systems[inc.Fault.By]; !ok {
				bad("incident %q: starve needs `by`, a system sharing the target", inc.ID)
			} else if !w.hasEdge(inc.Fault.By, inc.Fault.Target) {
				bad("incident %q: %q has no shared_infrastructure edge to %q", inc.ID, inc.Fault.By, inc.Fault.Target)
			}
		} else if inc.Fault.By != "" {
			bad("incident %q: `by` is only for starve", inc.ID)
		}
		if inc.Mechanism != "" && !isMechanism(inc.Mechanism) {
			bad("incident %q: mechanism %q is not one of %v", inc.ID, inc.Mechanism, Mechanisms)
		}
		if inc.Window.Start.IsZero() || inc.Window.End.IsZero() {
			bad("incident %q: window start and end required", inc.ID)
		} else {
			if inc.Window.Start.Location().String() != "UTC" || inc.Window.End.Location().String() != "UTC" {
				bad("incident %q: window must be UTC (write it with a Z)", inc.ID)
			}
			if !inc.Window.End.After(inc.Window.Start) {
				bad("incident %q: window end must be after start", inc.ID)
			}
			hEnd := w.Horizon.Start.Add(time_hours(w.Horizon.Hours))
			if inc.Window.Start.Before(w.Horizon.Start) || inc.Window.End.After(hEnd) {
				bad("incident %q: window lies outside the horizon", inc.ID)
			}
		}
	}

	// Until the generator can attribute a loss between concurrent incidents,
	// windows must not overlap.
	for i := range w.Incidents {
		for j := i + 1; j < len(w.Incidents); j++ {
			a, b := w.Incidents[i].Window, w.Incidents[j].Window
			if a.Start.Before(b.End) && b.Start.Before(a.End) {
				bad("incidents %q and %q: windows overlap; concurrent incidents are not attributed yet", w.Incidents[i].ID, w.Incidents[j].ID)
			}
		}
	}

	for i, d := range w.Degradations {
		if !degradationKinds[d.Kind] {
			bad("degradations[%d]: kind %q unknown", i, d.Kind)
		}
		switch d.Kind {
		case DegradeDropEdges, DegradeProvisionedOnly, DegradeWrongScope, DegradeImpactUnknown:
			if d.Fraction <= 0 || d.Fraction > 1 {
				bad("degradations[%d] %s: fraction %v not in (0,1]", i, d.Kind, d.Fraction)
			}
		case DegradeSkewVerified:
			if d.Days <= 0 {
				bad("degradations[%d] %s: days must be positive", i, d.Kind)
			}
		case DegradeShiftIncident:
			if d.Hours == 0 {
				bad("degradations[%d] %s: hours must be non-zero", i, d.Kind)
			}
			// A shifted window must still lie on the data: a window moved
			// off the horizon tests the consumer's extrapolation fallback,
			// not the mistake the degradation claims to make.
			shift := time_hours(d.Hours)
			for _, inc := range w.Incidents {
				if inc.Window.Start.IsZero() {
					continue
				}
				if inc.Window.Start.Add(shift).Before(w.Horizon.Start) || inc.Window.End.Add(shift).After(w.Horizon.End()) {
					bad("degradations[%d] %s: incident %q shifted by %dh leaves the horizon", i, d.Kind, inc.ID, d.Hours)
				}
			}
		}
	}

	if b := w.Backtest; b != nil {
		if b.MaxRatio < 1 {
			bad("backtest.max_ratio: must be >= 1, got %v", b.MaxRatio)
		}
		if b.RankingTopN < 0 || b.MinIncidents < 0 {
			bad("backtest: ranking_top_n and min_incidents must be >= 0 (0 means the harness's default)")
		}
		// An upper bound only: a fault beyond the observer's registers
		// produces no harness row, which the exporter checks exactly.
		if b.MinIncidents > len(w.Incidents) {
			bad("backtest.min_incidents is %d but the world has %d incident(s)", b.MinIncidents, len(w.Incidents))
		}
		if b.DeclaredAt.IsZero() {
			bad("backtest.declared_at: required; the tolerance is declared before any run")
		} else if b.DeclaredAt.Location().String() != "UTC" {
			bad("backtest.declared_at: must be UTC (write it with a Z)")
		}
		if b.DeclaredBy == "" {
			bad("backtest.declared_by: required")
		}
		for _, m := range b.RequiredMechanisms {
			if !isMechanism(m) {
				bad("backtest.required_mechanisms: %q is not one of %v", m, Mechanisms)
			}
		}
	}

	errs = append(errs, lintNothingReal(w)...)
	return errors.Join(errs...)
}

func isMechanism(m string) bool {
	for _, k := range Mechanisms {
		if k == m {
			return true
		}
	}
	return false
}

func (w *World) isPopulation(id string) bool {
	for _, p := range w.Populations {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (w *World) hasEdge(from, on string) bool {
	for _, d := range w.AllDependencies() {
		if d.From == from && d.On == on && d.Kind == "shared_infrastructure" {
			return true
		}
	}
	return false
}

// nothingReal is the lint for AGENTS.md's "Nothing real": a spec that names a
// host, URL, IP or card-number-shaped digit run is invalid. It walks every
// string in the world. It cannot know an organisation's name is real; that
// stays a review rule.
var (
	urlLike  = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://`)
	hostLike = regexp.MustCompile(`(?i)\b(?:[a-z0-9-]+\.)+(?:com|net|org|io|co|dev|app|cloud|bank|uk|au|nz|us|de|fr|eu|biz|info|me)\b`)
	ipLike   = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	panLike  = regexp.MustCompile(`\b\d{13,19}\b`)
)

// LintText applies the nothing-real lint to generated prose (bundle
// artifacts): it returns an error naming the first URL, hostname, IP address
// or card-number-shaped digit run in s.
func LintText(where, s string) error {
	for _, re := range []struct {
		re   *regexp.Regexp
		what string
	}{{urlLike, "a URL"}, {hostLike, "a hostname"}, {ipLike, "an IP address"}, {panLike, "a card number"}} {
		if m := re.re.FindString(s); m != "" {
			return fmt.Errorf("%s: %q looks like %s; nothing real in a bundle", where, m, re.what)
		}
	}
	return nil
}

// systemEndpoint is the path of the two fields allowlisted out of the lint:
// a system's host and address, which Validate checks against testHost and
// privateAddress instead.
var systemEndpoint = regexp.MustCompile(`^world\.parties\[\d+\]\.systems\[\d+\]\.(host|address)$`)

// testHost is a DNS name under `.test`, reserved by RFC 2606 and RFC 6761:
// it can never resolve to anything real.
var testHost = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+test$`)

// privateAddress is an IPv4 address that cannot be a real public endpoint:
// RFC 1918 private space or an RFC 5737 documentation range.
func privateAddress(s string) bool {
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is4() {
		return false
	}
	for _, p := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24"} {
		if netip.MustParsePrefix(p).Contains(a) {
			return true
		}
	}
	return false
}

func lintNothingReal(w *World) []error {
	var errs []error
	walkStrings(reflect.ValueOf(w), "world", func(path, s string) {
		if systemEndpoint.MatchString(path) {
			return
		}
		switch {
		case urlLike.MatchString(s):
			errs = append(errs, fmt.Errorf("%s: %q looks like a URL; nothing real in a spec", path, s))
		case hostLike.MatchString(s):
			errs = append(errs, fmt.Errorf("%s: %q looks like a hostname; nothing real in a spec", path, s))
		case ipLike.MatchString(s):
			errs = append(errs, fmt.Errorf("%s: %q looks like an IP address; nothing real in a spec", path, s))
		case panLike.MatchString(s):
			errs = append(errs, fmt.Errorf("%s: %q looks like a card number; nothing real in a spec", path, s))
		}
	})
	return errs
}

func walkStrings(v reflect.Value, path string, f func(path, s string)) {
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface:
		if !v.IsNil() {
			walkStrings(v.Elem(), path, f)
		}
	case reflect.Struct:
		if _, isTime := v.Interface().(interface{ UnixNano() int64 }); isTime {
			return
		}
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if t.Field(i).IsExported() {
				walkStrings(v.Field(i), path+"."+strings.ToLower(t.Field(i).Name), f)
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			walkStrings(v.Index(i), fmt.Sprintf("%s[%d]", path, i), f)
		}
	case reflect.Map:
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i].Interface()) < fmt.Sprint(keys[j].Interface()) })
		for _, k := range keys {
			if k.Kind() == reflect.String {
				f(path+"."+k.String(), k.String())
			}
			walkStrings(v.MapIndex(k), fmt.Sprintf("%s[%v]", path, k.Interface()), f)
		}
	case reflect.String:
		f(path, v.String())
	}
}
