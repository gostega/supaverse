// Package spec is the world description: everything needed to regenerate a
// population deterministically from a seed. Both engines (gen, emu) read it
// and nothing else; the spec is the contract between them (AGENTS.md: one
// spec, two engines).
//
// References between things are strings. A system is referred to as
// "<party>/<system>"; inside a party's own blocks the party may be omitted
// and Normalize fills it in, so every reference is fully qualified after Load.
package spec

import "time"

// Fidelity levels (docs/design.md). Only Statistical is implemented today.
const (
	LevelStatistical   = 0
	LevelTrafficSource = 1
	LevelActors        = 2
	LevelSystems       = 3
	LevelInternals     = 4
)

// World is the whole spec file.
type World struct {
	Version int    `yaml:"version" json:"version"`
	Name    string `yaml:"name" json:"name,omitempty"`
	Title   string `yaml:"title" json:"title,omitempty"`
	// Seed is the default world seed. The CLI's --seed overrides it; the
	// bundle records whichever was used.
	Seed    uint64  `yaml:"seed" json:"seed"`
	Horizon Horizon `yaml:"horizon" json:"horizon"`
	// Metric is the default volume metric id for products that do not name
	// one (blast-radius: "declared once in config, never inferred").
	Metric string `yaml:"metric" json:"metric,omitempty"`
	// Observer is the party from whose viewpoint bundles are exported; Depth
	// is how many relationship hops count as "customers" (docs/design.md).
	Observer string   `yaml:"observer" json:"observer"`
	Depth    int      `yaml:"depth" json:"depth"`
	Fidelity Fidelity `yaml:"fidelity" json:"fidelity"`

	Curves       map[string]Curve   `yaml:"curves" json:"curves"`
	Personas     map[string]Persona `yaml:"personas" json:"personas"`
	Parties      []Party            `yaml:"parties" json:"parties"`
	Populations  []Population       `yaml:"populations" json:"populations"`
	Incidents    []Incident         `yaml:"incidents" json:"incidents"`
	Degradations []Degradation      `yaml:"degradations" json:"degradations"`
	Backtest     *Backtest          `yaml:"backtest" json:"backtest,omitempty"`
}

// Horizon is the simulated period. Hourly buckets from Start for Hours hours.
type Horizon struct {
	Start time.Time `yaml:"start" json:"start"`
	Hours int       `yaml:"hours" json:"hours,omitempty"`
	// BucketHours is the length of the volume buckets the registers export:
	// 1 (the default) for hourly, 24 for daily. Generation and truth stay
	// hourly whatever it says; only exposure_unit_volume is aggregated, the
	// way an organisation whose warehouse keeps daily totals would see it.
	BucketHours int `yaml:"bucket_hours,omitempty" json:"bucket_hours,omitempty"`
}

// Bucket is the exported volume bucket length in hours.
func (h Horizon) Bucket() int {
	if h.BucketHours <= 0 {
		return 1
	}
	return h.BucketHours
}

// Fidelity is the fidelity map: a default level and per-party overrides.
type Fidelity struct {
	Default   int            `yaml:"default" json:"default"`
	Overrides map[string]int `yaml:"overrides" json:"overrides"`
}

// Level returns the fidelity level a party runs at.
func (f Fidelity) Level(party string) int {
	if l, ok := f.Overrides[party]; ok {
		return l
	}
	return f.Default
}

// Curve shapes a persona's volume over the day and the week. Weights are
// relative; the generator normalises each to mean 1 so a persona's
// hourly_value is its average hour, not its peak.
type Curve struct {
	Hourly []float64 `yaml:"hourly" json:"hourly"` // 24 entries, local hour 0..23
	Weekly []float64 `yaml:"weekly" json:"weekly"` // 7 entries, Monday..Sunday
}

// LogNormal is a distribution given by its median and the sigma of ln(x).
// Median rather than mean because that is what a person can estimate.
type LogNormal struct {
	Median float64 `yaml:"median" json:"median"`
	Sigma  float64 `yaml:"sigma" json:"sigma"`
}

// Persona is parameterised behaviour, never prose (docs/design.md). Everything
// the generator needs to turn a party into volume and retry behaviour.
type Persona struct {
	Title string `yaml:"title" json:"title,omitempty"`
	// HourlyValue is the party's average hourly volume in the metric's units
	// (minor currency units for value metrics), drawn once per party.
	HourlyValue LogNormal `yaml:"hourly_value" json:"hourly_value"`
	// Ticket is the value of one intent (one purchase), drawn once per party.
	// Attempts per hour = hourly value / ticket.
	Ticket LogNormal `yaml:"ticket" json:"ticket"`
	Curve  string    `yaml:"curve" json:"curve"`
	// UTCOffsetHours aligns the curve to the party's local day. Timestamps
	// stay UTC everywhere; only the curve lookup is shifted.
	UTCOffsetHours int `yaml:"utc_offset_hours" json:"utc_offset_hours"`
	// Retries is how many times an intent is retried after a failure before
	// the party gives up. 0 means one attempt only.
	Retries int `yaml:"retries" json:"retries"`
	// Noise is the sigma of the multiplicative lognormal jitter applied to
	// every hour's expected value. 0 gives a perfectly smooth curve.
	Noise float64 `yaml:"noise" json:"noise"`
}

// Party is an organisation or a person declared explicitly in the spec (the
// observer, downstream providers). Generated parties come from Populations.
type Party struct {
	ID   string `yaml:"id" json:"id"`
	Kind string `yaml:"kind" json:"kind"` // gateway | merchant | bank | scheme | consumer | team
	Name string `yaml:"name" json:"name,omitempty"`
	// UTCOffsetHours is the party's local time, used only to write its own
	// documents (bundle artifacts/) the way its people would. Every
	// timestamp in data stays UTC.
	UTCOffsetHours int `yaml:"utc_offset_hours" json:"utc_offset_hours,omitempty"`
	// Systems the party runs. Present at every level as data; only run as
	// real services at level 3 and above.
	Systems      []System     `yaml:"systems" json:"systems"`
	Dependencies []Dependency `yaml:"dependencies" json:"dependencies"`
	// Products are what the party sells to its customers; each enters the
	// party's systems at one system.
	Products []Product `yaml:"products" json:"products"`
	// Processes is the party's severity framework: customer-facing outcomes
	// with the tier the party itself assigns them (blast-radius
	// critical_processes).
	Processes []Process `yaml:"processes" json:"processes"`
	// StatedTiers is where the framework names a system directly. Optional;
	// only feeds the derived-vs-stated diff.
	StatedTiers map[string]int `yaml:"stated_tiers" json:"stated_tiers"`
}

// System is a service a party runs.
type System struct {
	ID       string `yaml:"id" json:"id"`
	Name     string `yaml:"name" json:"name,omitempty"`
	Category string `yaml:"category" json:"category"` // blast-radius services.category
	Owner    string `yaml:"owner" json:"owner,omitempty"`
	// The fields below are optional and only the estate export reads them
	// (docs/estate.md). ConfigID is the organisation's own asset tag for the
	// system. Host and Address are where the system answers, in the
	// organisation's private network: Host must be a name under the reserved
	// `.test` domain and Address a private or documentation IP address, so
	// they are allowlisted by field and checked here (the nothing-real lint
	// rejects them anywhere else).
	ConfigID string `yaml:"config_id,omitempty" json:"config_id,omitempty"`
	Host     string `yaml:"host,omitempty" json:"host,omitempty"`
	Address  string `yaml:"address,omitempty" json:"address,omitempty"`
	// Rule is how the system's own reporter turns the fraction of its
	// requests failing into a state. ExpectEvery is how often, in seconds,
	// a reporter is expected to say so.
	Rule        *Rule `yaml:"rule,omitempty" json:"rule,omitempty"`
	ExpectEvery int   `yaml:"expect_every,omitempty" json:"expect_every,omitempty"`
}

// Rule is a system's reporting threshold. A reporter says `down` when the
// fraction of the system's own requests failing is at or above DownAt, and
// `degraded` when it is at or above DegradedAt (nil: never degraded).
// Below every threshold it says `up`.
type Rule struct {
	DownAt     float64  `yaml:"down_at" json:"down_at"`
	DegradedAt *float64 `yaml:"degraded_at" json:"degraded_at"`
}

// State is what a reporter following the rule says about a system whose own
// requests fail at fraction f.
func (r Rule) State(f float64) string {
	switch {
	case f >= r.DownAt:
		return StateDown
	case r.DegradedAt != nil && f >= *r.DegradedAt:
		return StateDegraded
	}
	return StateUp
}

// Reported states (docs/estate.md).
const (
	StateUp       = "up"
	StateDegraded = "degraded"
	StateDown     = "down"
)

// Dependency is a directed edge: From needs On. Both are system references.
// Loss is the world's TRUTH about the edge: the fraction of From's requests
// that fail when On has failed completely. It is what the registers' export
// writes as impact_factor in registers/ (the answer key) and what observed/
// may perturb.
type Dependency struct {
	From  string  `yaml:"from" json:"from"`
	On    string  `yaml:"on" json:"on"`
	Kind  string  `yaml:"kind" json:"kind"` // service_call | auth | data | shared_infrastructure
	Loss  float64 `yaml:"loss" json:"loss"` // default 1
	Notes string  `yaml:"notes" json:"notes,omitempty"`
}

// Product is something a party provides to its customers.
type Product struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name,omitempty"`
	Entry  string `yaml:"entry" json:"entry"`             // system reference where requests enter
	Metric string `yaml:"metric" json:"metric,omitempty"` // volume metric; defaults to World.Metric
}

// Process is one entry of a party's severity framework.
type Process struct {
	ID        string   `yaml:"id" json:"id"`
	Name      string   `yaml:"name" json:"name,omitempty"`
	Tier      int      `yaml:"tier" json:"tier"`
	DependsOn []string `yaml:"depends_on" json:"depends_on"` // system references
	Reference string   `yaml:"reference" json:"reference,omitempty"`
}

// Population generates Count parties of one kind that are all customers of
// the same provider. IDs are <prefix><index> zero-padded.
type Population struct {
	ID         string        `yaml:"id" json:"id"`
	Kind       string        `yaml:"kind" json:"kind"`
	Count      int           `yaml:"count" json:"count"`
	IDPrefix   string        `yaml:"id_prefix" json:"id_prefix"`
	CustomerOf string        `yaml:"customer_of" json:"customer_of"`
	Products   []ProductTake `yaml:"products" json:"products"`
	Personas   []Weighted    `yaml:"personas" json:"personas"`
	// Fallback is the contract's answer to "what does the customer do when
	// the provider fails" (docs/design.md open question: contract carries the
	// structure, persona carries the rates). Each rule is drawn independently
	// per party with its probability; at most one applies.
	Fallback []Fallback `yaml:"fallback" json:"fallback"`
}

// ProductTake says a generated party takes a product with a probability.
type ProductTake struct {
	ID          string  `yaml:"id" json:"id"`
	Probability float64 `yaml:"probability" json:"probability,omitempty"` // default 1
}

// Weighted is one entry of a persona mix.
type Weighted struct {
	Persona string  `yaml:"persona" json:"persona"`
	Weight  float64 `yaml:"weight" json:"weight"`
}

// Fallback is a failover arrangement: with Probability a party has one, and
// it keeps Keeps of the volume that would otherwise be lost.
type Fallback struct {
	Probability float64 `yaml:"probability" json:"probability,omitempty"`
	Keeps       float64 `yaml:"keeps" json:"keeps"`
	Note        string  `yaml:"note" json:"note,omitempty"`
}

// Incident is a fault applied over a UTC window.
type Incident struct {
	ID     string `yaml:"id" json:"id"`
	Title  string `yaml:"title" json:"title,omitempty"`
	Fault  Fault  `yaml:"fault" json:"fault"`
	Window Window `yaml:"window" json:"window"`
	// Mechanism is the failure mechanism this incident exercises, in the
	// consumer's vocabulary (blast-radius incidents.schema.json). Optional:
	// the exporter derives it from the fault and the graph when empty.
	Mechanism string `yaml:"mechanism" json:"mechanism,omitempty"`
}

// Mechanisms, as blast-radius's harness names them.
var Mechanisms = []string{"single_hop", "partial", "shared_infrastructure", "total", "boundary", "other"}

// Backtest is the pass criterion a consumer's harness scores itself
// against, declared by the world's author before any run (blast-radius
// backtest_tolerance.schema.json: "a tolerance chosen after seeing the
// numbers is a rationalisation"). Optional; when present the exporter writes
// it beside the registers. A zero ranking_top_n or min_incidents is omitted
// from the file and means the harness's default (3 and 1).
type Backtest struct {
	MaxRatio           float64   `yaml:"max_ratio" json:"max_ratio"`
	RankingTopN        int       `yaml:"ranking_top_n" json:"ranking_top_n,omitempty"`
	MinIncidents       int       `yaml:"min_incidents" json:"min_incidents,omitempty"`
	RequiredMechanisms []string  `yaml:"required_mechanisms" json:"required_mechanisms,omitempty"`
	DeclaredAt         time.Time `yaml:"declared_at" json:"declared_at"`
	DeclaredBy         string    `yaml:"declared_by" json:"declared_by"`
	Rationale          string    `yaml:"rationale" json:"rationale,omitempty"`
}

// Fault kinds. stop: the target fails completely (netlab's stop). degrade: a
// fraction Severity of requests to the target fail (what the proxy injects
// at level 1+). starve: the target is exhausted by By, a sibling that shares
// it, so the target fails for everyone (shared_infrastructure).
const (
	FaultStop    = "stop"
	FaultDegrade = "degrade"
	FaultStarve  = "starve"
)

// Fault is what is injected.
type Fault struct {
	Kind     string  `yaml:"kind" json:"kind"`
	Target   string  `yaml:"target" json:"target"`               // system reference
	Severity float64 `yaml:"severity" json:"severity,omitempty"` // degrade only; fraction failing, default 1
	By       string  `yaml:"by" json:"by,omitempty"`             // starve only; the system doing the starving
}

// Window is a UTC interval, end exclusive.
type Window struct {
	Start time.Time `yaml:"start" json:"start"`
	End   time.Time `yaml:"end" json:"end"`
}

// Degradation kinds, each a thing real organisations' registers have
// (docs/bundle.md). Parameters are named so a score can be plotted against
// them.
const (
	DegradeDropEdges       = "drop_edges"         // Fraction of dependency edges missing
	DegradeProvisionedOnly = "provisioned_only"   // Fraction of usage rows downgraded to provisioned/config_flag
	DegradeSkewVerified    = "skew_last_verified" // last_verified_at moved Days into the past
	DegradeWrongScope      = "wrong_scope"        // Fraction of volume rows with scope unknown
	DegradeShiftIncident   = "shift_incident"     // incident window shifted by Hours (a timezone mistake)
	DegradeImpactUnknown   = "impact_unknown"     // Fraction of edges lose their impact_factor (back to the default 1.0)
)

// Degradation is one named perturbation applied to observed/.
type Degradation struct {
	Kind     string  `yaml:"kind" json:"kind"`
	Fraction float64 `yaml:"fraction" json:"fraction,omitempty"`
	Days     int     `yaml:"days" json:"days,omitempty"`
	Hours    int     `yaml:"hours" json:"hours,omitempty"`
	Note     string  `yaml:"note" json:"note,omitempty"`
}
