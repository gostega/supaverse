package spec

import (
	"fmt"
	"strings"
	"testing"
)

func TestExampleWorldLoads(t *testing.T) {
	w, err := Load("worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if w.Parties[0].Dependencies[0].From != "gateway/api-edge" {
		t.Errorf("references not qualified: %q", w.Parties[0].Dependencies[0].From)
	}
	if w.Parties[0].Dependencies[1].Loss != 1 {
		t.Errorf("loss default not applied: %v", w.Parties[0].Dependencies[1].Loss)
	}
	if w.Incidents[0].Fault.Target != "gateway/auth" {
		t.Errorf("fault target not qualified: %q", w.Incidents[0].Fault.Target)
	}
	if w.Parties[0].Products[0].Metric != w.Metric {
		t.Errorf("product metric default not applied")
	}
}

func TestUnknownFieldIsAnError(t *testing.T) {
	_, err := Parse([]byte("version: 1\nnmae: x\n"))
	if err == nil || !strings.Contains(err.Error(), "nmae") {
		t.Fatalf("want unknown-field error, got %v", err)
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	src := `
version: 1
name: broken
seed: 1
horizon: { start: 2026-01-01T00:00:00Z, hours: 24 }
metric: m
observer: nobody
curves:
  c: { hourly: [1, 2], weekly: [1] }
personas:
  p: { hourly_value: {median: 1}, ticket: {median: 1}, curve: nope }
parties:
  - id: g
    kind: gateway
    systems: [{ id: a }, { id: a }]
    dependencies: [{ from: a, on: b }, { from: a, on: a, kind: weird }]
    products: [{ id: x, entry: zzz }]
populations:
  - id: pop
    kind: merchant
    count: 0
    customer_of: g
    products: [{ id: y }]
    personas: [{ persona: p, weight: 1 }]
incidents:
  - id: i
    fault: { kind: starve, target: g/a }
    window: { start: 2026-01-02T00:00:00Z, end: 2026-01-01T00:00:00Z }
`
	_, err := Parse([]byte(src))
	if err == nil {
		t.Fatal("want errors")
	}
	for _, want := range []string{
		"observer: \"nobody\"", "duplicate id", "no such system", "on itself", "kind \"weird\"",
		"entry \"g/zzz\"", "count must be positive", "not sold by", "curve \"nope\"",
		"hourly needs 24", "weekly needs 7", "starve needs `by`", "end must be after start",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in:\n%v", want, err)
		}
	}
}

func TestNothingReal(t *testing.T) {
	base := `
version: 1
name: w
seed: 1
horizon: { start: 2026-01-01T00:00:00Z, hours: 1 }
metric: m
observer: g
parties:
  - id: g
    kind: gateway
    name: %s
    systems: [{ id: a }]
`
	for _, bad := range []string{
		"see https://example.test/x", "api.somebank.com", "10.0.0.1", "card 4111111111111111",
	} {
		_, err := Parse([]byte(strings.Replace(base, "%s", bad, 1)))
		if err == nil || !strings.Contains(err.Error(), "nothing real") {
			t.Errorf("%q: want nothing-real error, got %v", bad, err)
		}
	}
	if _, err := Parse([]byte(strings.Replace(base, "%s", "Toy Gateway v2.1", 1))); err != nil {
		t.Errorf("innocent name rejected: %v", err)
	}
}

func TestLocalTimestampsRejected(t *testing.T) {
	src := `
version: 1
name: w
seed: 1
horizon: { start: 2026-01-01T00:00:00+10:00, hours: 1 }
metric: m
observer: g
parties: [{ id: g, kind: gateway }]
`
	_, err := Parse([]byte(src))
	if err == nil || !strings.Contains(err.Error(), "must be UTC") {
		t.Fatalf("want UTC error, got %v", err)
	}
}

func TestShiftedIncidentMustStayOnTheHorizon(t *testing.T) {
	w, err := Load("worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	w.Degradations = append(w.Degradations, Degradation{Kind: DegradeShiftIncident, Hours: 10})
	err = w.Validate()
	if err == nil || !strings.Contains(err.Error(), "leaves the horizon") {
		t.Fatalf("a +10h shift pushes inc-0002 past the horizon and must be rejected, got %v", err)
	}
}

func TestSeverityIsOnlyForDegrade(t *testing.T) {
	w, err := Load("worlds/toy-gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if w.Incidents[0].Fault.Severity != 0 {
		t.Errorf("stop fault carries severity %v", w.Incidents[0].Fault.Severity)
	}
	if w.Incidents[3].Fault.Severity != 0.3 {
		t.Errorf("degrade fault lost its severity: %v", w.Incidents[3].Fault.Severity)
	}
	w.Incidents[0].Fault.Severity = 0.5
	if err := w.Validate(); err == nil || !strings.Contains(err.Error(), "only for degrade") {
		t.Fatalf("severity on a stop must be rejected, got %v", err)
	}
}

func TestCheckOutputIsOrdered(t *testing.T) {
	src := `
version: 1
name: w
seed: 1
horizon: { start: 2026-01-01T00:00:00Z, hours: 1 }
metric: m
observer: g
curves:
  b: { hourly: [1], weekly: [1] }
  a: { hourly: [1], weekly: [1] }
  c: { hourly: [1], weekly: [1] }
parties: [{ id: g, kind: gateway }]
`
	var first string
	for i := 0; i < 5; i++ {
		_, err := Parse([]byte(src))
		if err == nil {
			t.Fatal("want errors")
		}
		if first == "" {
			first = err.Error()
		} else if err.Error() != first {
			t.Fatal("validation output changed between runs")
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(first), `curve "a"`) {
		t.Errorf("errors not in key order:\n%s", first)
	}
}

func TestBucketHoursMustTileTheDay(t *testing.T) {
	for _, tc := range []struct {
		bucket int
		start  string
		hours  int
		want   string
	}{
		{5, "2026-01-01T00:00:00Z", 24, "must divide a day"},
		{24, "2026-01-01T00:00:00Z", 36, "does not divide horizon.hours"},
		{24, "2026-01-01T06:00:00Z", 48, "bucket boundary"},
	} {
		src := fmt.Sprintf("version: 1\nname: w\nseed: 1\nhorizon: { start: %s, hours: %d, bucket_hours: %d }\nmetric: m\nobserver: g\nparties: [{ id: g, kind: gateway }]\n", tc.start, tc.hours, tc.bucket)
		if _, err := Parse([]byte(src)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("bucket %d from %s over %dh: want %q, got %v", tc.bucket, tc.start, tc.hours, tc.want, err)
		}
	}
	w, err := Load("worlds/tenancy-saas.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if w.Horizon.Bucket() != 24 {
		t.Errorf("tenancy-saas exports daily buckets, got %d", w.Horizon.Bucket())
	}
}

func TestSystemEndpointsAreAllowlistedByField(t *testing.T) {
	base := `
version: 1
name: w
seed: 1
horizon: { start: 2026-01-01T00:00:00Z, hours: 1 }
metric: m
observer: g
parties:
  - id: g
    kind: clinic
    systems: [{ id: a, %s }]
`
	ok := "host: dnsmasq.lab.test, address: 172.28.0.11, rule: { down_at: 0.5, degraded_at: 0.2 }, expect_every: 300"
	if _, err := Parse([]byte(strings.Replace(base, "%s", ok, 1))); err != nil {
		t.Fatalf("reserved host and private address rejected: %v", err)
	}
	for field, want := range map[string]string{
		"host: api.somebank.com":                         "reserved .test",
		"host: lab.test.example":                         "reserved .test",
		"address: 8.8.8.8":                               "private (RFC 1918)",
		"address: not-an-ip":                             "private (RFC 1918)",
		"name: reach it at 172.28.0.11":                  "looks like an IP address",
		"name: dnsmasq.lab.test, owner: x.somewhere.com": "looks like a hostname",
		"rule: { down_at: 0 }":                           "rule.down_at",
		"rule: { down_at: 0.5, degraded_at: 0.5 }":       "rule.degraded_at",
		"expect_every: -1":                               "expect_every",
	} {
		_, err := Parse([]byte(strings.Replace(base, "%s", field, 1)))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", field, want, err)
		}
	}
}
