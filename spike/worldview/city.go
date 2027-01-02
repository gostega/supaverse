package main

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gostega/supaverse/gen"
	"github.com/gostega/supaverse/internal/version"
	"github.com/gostega/supaverse/spec"
)

// The city: every organisation in every example world on one map.
//
// What a world already says about an organisation is used as it is: what it
// is, its time zone, its volume, its average sale, who provides what to it,
// what it runs. What a world does not say (a name for a generated customer, a
// street address, a shelf of products, who it buys stock from) is made up
// here, from the same seed with gen.NewStream labels of its own, so it never
// disturbs a draw the generator makes. See README.md for the split.

// cityHours is the week the map's clock runs over. Every example world starts
// on a Monday at 00:00 UTC, so they share it by weekday.
const cityHours = 168

type item struct {
	Name  string  `json:"n"`
	Price float64 `json:"p,omitempty"` // in hundredths, like the worlds' money
}

type link struct {
	To  string `json:"to"`
	For string `json:"for"`
}

type company struct {
	ID       string   `json:"id"` // "<world>/<party>"
	World    string   `json:"world"`
	Party    string   `json:"party"`
	Name     string   `json:"name"`
	Trade    string   `json:"trade"`
	Group    string   `json:"group"` // colour on the map
	Persona  string   `json:"persona,omitempty"`
	Owner    string   `json:"owner,omitempty"`
	Town     int      `json:"town"`
	Address  string   `json:"address"`
	Size     int      `json:"size"` // 1 shop, 2 mid-size, 3 a whole block
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	W        float64  `json:"w"`
	D        float64  `json:"d"`
	Front    int      `json:"front"` // street row it faces
	Provider string   `json:"provider,omitempty"`
	Takes    []string `json:"takes,omitempty"`
	Keeps    float64  `json:"keeps,omitempty"`
	Retries  int      `json:"retries,omitempty"`
	Ticket   float64  `json:"ticket,omitempty"`
	Unit     string   `json:"unit,omitempty"` // money | requests
	Volume   []int64  `json:"volume,omitempty"`
	Sells    []item   `json:"sells"`
	Buys     []link   `json:"buys,omitempty"`    // made up
	Depends  []link   `json:"depends,omitempty"` // the world's: a system of ours needs one of theirs
	Systems  []string `json:"systems,omitempty"`
	need     []string // tags of what it buys
	gives    string   // tag of what it supplies to other companies
	offset   int      // UTC offset

}

type cityIncident struct {
	ID     string  `json:"id"`
	World  string  `json:"world"`
	Title  string  `json:"title"`
	At     string  `json:"at"`    // company whose system broke
	Hits   string  `json:"hits"`  // company whose customers feel it
	Start  float64 `json:"start"` // hours from Monday 00:00 UTC
	End    float64 `json:"end"`
	Fails  float64 `json:"fails"`  // share of attempts at its main product that fail
	Replay bool    `json:"replay"` // the incident page has it
}

type block struct {
	Col  int    `json:"c"`
	Row  int    `json:"r"`
	Kind string `json:"k"` // shops | park | homes
	Free []int  `json:"free,omitempty"`
}

type town struct {
	Name    string   `json:"name"`
	Offset  int      `json:"utc"`
	Lat     float64  `json:"lat"`
	Lon     float64  `json:"lon"`
	N       int      `json:"n"` // blocks per side
	X       float64  `json:"x"`
	Y       float64  `json:"y"`
	Streets []string `json:"streets"`
	Blocks  []block  `json:"blocks"`
}

// Block and road sizes in map units. The page reads them from the JSON.
const (
	blockSize = 6.0
	roadWidth = 1.6
)

func dumpCity(dir string) ([]byte, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	var worlds []*spec.World
	for _, p := range paths {
		w, err := spec.Load(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		worlds = append(worlds, w)
	}
	if len(worlds) == 0 {
		return nil, fmt.Errorf("no worlds in %s; run from the repository root or pass -specs", dir)
	}
	return drawCity(worlds)
}

func drawCity(worlds []*spec.World) ([]byte, error) {
	var cos []*company
	incs := []cityIncident{}
	var seed uint64
	for _, w := range worlds {
		seed ^= w.Seed
		c, i, err := cityWorld(w)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", w.Name, err)
		}
		cos = append(cos, c...)
		incs = append(incs, i...)
	}
	nameAll(seed, cos)
	towns, width := settle(seed, cos)
	supply(seed, cos)
	sort.SliceStable(incs, func(i, j int) bool { return incs[i].Start < incs[j].Start })
	return json.Marshal(map[string]any{
		"version": version.Version, "hours": cityHours, "block": blockSize, "road": roadWidth, "globe": width, "lon0": globeLon,
		"towns": towns, "companies": cos, "incidents": incs,
	})
}

func cityWorld(w *spec.World) ([]*company, []cityIncident, error) {
	if !w.Horizon.Start.Equal(w.Horizon.Start.Truncate(24*3600e9)) || w.Horizon.Start.Weekday() != 1 {
		return nil, nil, fmt.Errorf("the map lines worlds up by weekday and needs a horizon starting Monday 00:00 UTC, got %s", w.Horizon.Start)
	}
	cid := func(party string) string { return w.Name + "/" + party }
	partyOf := func(ref string) string { p, _, _ := strings.Cut(ref, "/"); return p }

	// The same generator over a full week. Each hour's draw follows the last
	// on the party's own stream, so the world's declared hours are unchanged
	// and the rest carry on from them (TestTheWeekContinuesTheWorld).
	week := *w
	week.Horizon.Hours = cityHours
	week.Incidents = nil
	run, err := gen.Generate(&week, w.Seed)
	if err != nil {
		return nil, nil, err
	}

	var out []*company
	for _, p := range w.Parties {
		c := &company{ID: cid(p.ID), World: w.Name, Party: p.ID, Name: p.Name, Size: 3, Group: "provider", offset: p.UTCOffsetHours}
		c.Trade = providerTrade[p.Kind]
		if c.Trade == "" {
			c.Trade = strings.ToUpper(p.Kind[:1]) + p.Kind[1:]
		}
		if p.Kind == "clinic" {
			c.Size, c.Group = 2, "health"
		}
		name := map[string]string{}
		for _, s := range p.Systems {
			c.Systems = append(c.Systems, s.Name)
			name[p.ID+"/"+s.ID] = s.Name
		}
		for _, pr := range p.Products {
			c.Sells = append(c.Sells, item{Name: pr.Name})
		}
		if len(p.Products) == 0 { // a supplier beyond the boundary: what others call is what it sells
			for _, s := range p.Systems {
				c.Sells = append(c.Sells, item{Name: s.Name})
			}
		}
		for _, d := range p.Dependencies {
			if on := partyOf(d.On); on != p.ID {
				for _, s := range w.Party(on).Systems {
					if on+"/"+s.ID == d.On {
						c.Depends = append(c.Depends, link{To: cid(on), For: name[d.From] + " needs " + s.Name})
					}
				}
			}
		}
		out = append(out, c)
	}

	for _, u := range run.Units {
		per := w.Personas[u.Persona]
		c := &company{ID: cid(u.ID), World: w.Name, Party: u.ID, Persona: per.Title, offset: per.UTCOffsetHours,
			Provider: cid(u.Provider), Retries: per.Retries, Unit: "requests"}
		// Volume is in the world's own metric, so a product counted in
		// another one is listed but not added in. A customer that takes
		// nothing has a week of zeros.
		c.Volume = make([]int64, cityHours)
		for _, pid := range u.Products {
			for _, pr := range w.Party(u.Provider).Products {
				if pr.ID != pid {
					continue
				}
				c.Takes = append(c.Takes, pr.Name)
				if pr.Metric == w.Metric {
					for h, v := range u.Volume[pid] {
						c.Volume[h] += int64(math.Round(v))
					}
				}
			}
		}
		if u.Fallback != nil {
			c.Keeps = u.Fallback.Keeps
		}
		if strings.Contains(w.Metric, "value") {
			c.Unit, c.Ticket = "money", math.Round(u.Ticket)
			if c.Ticket == 0 { // under half a cent: the page divides by it
				c.Ticket = u.Ticket
			}
		}
		// A trade whose usual basket is near this party's average sale is
		// likelier, so what it sells fits what it takes.
		s := gen.NewStream(w.Seed, u.Population, u.ID, "city:trade")
		list := trades[u.Persona]
		if list == nil {
			return nil, nil, fmt.Errorf("no trades for persona %q; add some to trades in citynames.go", u.Persona)
		}
		weights := make([]float64, len(list))
		for i, t := range list {
			weights[i] = 1
			if c.Ticket > 0 && t.basket > 0 {
				d := math.Log(c.Ticket / 100 / t.basket)
				weights[i] = math.Exp(-3 * d * d)
			}
		}
		t := list[s.Pick(weights)]
		c.Trade, c.Group, c.Size, c.need, c.gives = t.name, t.group, t.size, t.needs, t.gives
		scale := 1.0
		if c.Ticket > 0 && t.basket > 0 {
			scale = math.Max(0.6, math.Min(1.7, c.Ticket/100/t.basket))
		}
		for _, it := range t.sells {
			c.Sells = append(c.Sells, item{it.Name, math.Round(it.Price*scale*2) * 50})
		}
		out = append(out, c)
	}

	var incs []cityIncident
	obs := w.Party(w.Observer)
	// what each of the observer's products takes in over the week, in the
	// world's own metric: an outage's share is over all of it
	tried := map[string]float64{}
	for _, u := range run.Units {
		for _, pr := range obs.Products {
			if u.Provider == obs.ID && pr.Metric == w.Metric {
				for _, v := range u.Volume[pr.ID] {
					tried[pr.ID] += v
				}
			}
		}
	}
	for _, i := range w.Incidents {
		imp := gen.Impair(w, i.Fault)
		x := cityIncident{ID: i.ID, World: w.Name, Title: i.Title, At: cid(partyOf(i.Fault.Target)), Hits: cid(w.Observer),
			Start: i.Window.Start.Sub(w.Horizon.Start).Hours(), End: i.Window.End.Sub(w.Horizon.Start).Hours(), Replay: len(w.Populations) > 0}
		if len(w.Populations) > 0 {
			sum := 0.0
			for _, pr := range obs.Products {
				if v := tried[pr.ID]; v > 0 {
					sum += v
					x.Fails += (imp[pr.Entry] - x.Fails) * (v / sum)
				}
			}
		} else { // the clinic's products are journeys; say how bad the worst-hit one is
			for _, pr := range obs.Products {
				x.Fails = math.Max(x.Fails, imp[pr.Entry])
			}
		}
		incs = append(incs, x)
	}
	return out, incs, nil
}

func pick(s *gen.Stream, xs []string) string { return xs[int(s.Float64()*float64(len(xs)))] }

// nameAll gives each generated company an owner and a name its trade would
// use, often the owner's. A name is used once on the whole map.
func nameAll(seed uint64, cos []*company) {
	used := map[string]bool{}
	for _, c := range cos {
		if c.Name != "" {
			used[c.Name] = true
		}
	}
	for _, c := range cos {
		if c.Name != "" {
			continue
		}
		s := gen.NewStream(seed, c.ID, "city:name")
		last, first := surnames[c.offset], firstNames[c.offset]
		if last == nil {
			last, first = surnames[0], firstNames[0]
		}
		forms := tradeNames[c.Trade]
		for try := 1; c.Name == ""; try++ {
			owner, partner := pick(s, last), pick(s, last)
			n := strings.NewReplacer("{s}", owner, "{t}", partner).Replace(pick(s, forms))
			if try > 200 { // every name this trade has is taken
				n = fmt.Sprintf("%s %d", n, len(used)+1)
			}
			if used[n] || owner == partner {
				continue
			}
			used[n] = true
			c.Name, c.Owner = n, pick(s, first)+" "+owner
		}
	}
}

// settle puts every company in the town of its time zone and on a street.
// Whole-block companies take the middle, then mid-size, then shops; homes and
// parks fill the rest.
func settle(seed uint64, cos []*company) ([]town, float64) {
	byOff := map[int][]*company{}
	var offs []int
	for _, c := range cos {
		if byOff[c.offset] == nil {
			offs = append(offs, c.offset)
		}
		byOff[c.offset] = append(byOff[c.offset], c)
	}
	sort.Ints(offs)
	var towns []town
	for ti, off := range offs {
		s := gen.NewStream(seed, fmt.Sprint(off), "city:town")
		here := byOff[off]
		sort.SliceStable(here, func(i, j int) bool {
			if here[i].Size != here[j].Size {
				return here[i].Size > here[j].Size
			}
			return here[i].Group == "provider" && here[j].Group != "provider"
		})
		// group companies into blocks
		perBlock := map[int]int{3: 1, 2: 4, 1: 6}
		var groups [][]*company
		for i := 0; i < len(here); {
			n := 1
			for n < perBlock[here[i].Size] && i+n < len(here) && here[i+n].Size == here[i].Size {
				n++
			}
			groups = append(groups, here[i:i+n])
			i += n
		}
		n := int(math.Ceil(math.Sqrt(float64(len(groups)) + 4)))
		t := town{Name: townName(off), Offset: off, N: n}
		if p, ok := places[off]; ok {
			t.Lat, t.Lon = p.lat, p.lon
		} else { // a zone with no city chosen yet: the middle of its band
			t.Lon = float64(off) * 15
			// -12 and +12 share a meridian, as do -11 and +13: one goes south, the other north
			if off >= 12 {
				t.Lat = 25
			} else if off <= -12 {
				t.Lat = -25
			}
		}
		t.X, t.Y = onGlobe(t.Lat, t.Lon)
		names := append([]string(nil), streetNames...)
		for i := 0; len(names) < n+1; i++ { // a town too big for the list: Ropewalk 2
			names = append(names, fmt.Sprintf("%s %d", streetNames[i%len(streetNames)], i/len(streetNames)+2))
		}
		for i := 0; i < n+1; i++ {
			j := i + int(s.Float64()*float64(len(names)-i))
			names[i], names[j] = names[j], names[i]
			t.Streets = append(t.Streets, names[i])
		}
		type cell struct {
			c, r int
			d    float64
		}
		var cells []cell
		mid := float64(n-1) / 2
		for r := 0; r < n; r++ {
			for c := 0; c < n; c++ {
				cells = append(cells, cell{c, r, math.Hypot(float64(c)-mid, float64(r)-mid) + 0.6*s.Float64()})
			}
		}
		sort.SliceStable(cells, func(i, j int) bool { return cells[i].d < cells[j].d })
		// one park near the middle, whatever is over becomes homes
		park := 2
		gi := 0
		for i, cl := range cells {
			b := block{Col: cl.c, Row: cl.r, Kind: "shops"}
			switch {
			case i == park || gi >= len(groups) && i == len(cells)-1:
				b.Kind = "park"
			case gi >= len(groups):
				b.Kind = "homes"
			default:
				b.Free = lots(&t, ti, cl.c, cl.r, groups[gi])
				gi++
			}
			t.Blocks = append(t.Blocks, b)
		}
		towns = append(towns, t)
	}
	return towns, spread(towns)
}

// lots places a block's companies, two rows back to back, and returns the
// empty lots. An address is the street the front door is on and a number that
// counts up along it, odd on one side and even on the other.
func lots(t *town, ti, col, row int, g []*company) []int {
	pitch := blockSize + roadWidth
	across := map[int]int{3: 1, 2: 2, 1: 3}[g[0].Size]
	rows := 2
	if g[0].Size == 3 {
		rows = 1
	}
	w, d := blockSize/float64(across), blockSize/float64(rows)
	for i, c := range g {
		lx, ly := i%across, i/across
		c.Town, c.W, c.D = ti, w, d
		c.X = float64(col)*pitch + roadWidth + float64(lx)*w
		c.Y = float64(row)*pitch + roadWidth + float64(ly)*d
		c.Front = row + ly
		side := 1 // the lot above a street is odd, the lot below is even
		if c.Front == row && rows == 2 || rows == 1 {
			side = 0
		}
		if rows == 1 {
			c.Front = row + 1
			side = 1
		}
		n := 2*(col*6+lx*(6/across)) + 2 - side
		c.Address = fmt.Sprintf("%d %s, %s", n, t.Streets[c.Front], t.Name)
	}
	var free []int
	for i := len(g); i < across*rows; i++ {
		free = append(free, i)
	}
	if across == 2 { // mark mid-size lots apart from shop lots
		for i := range free {
			free[i] += 10
		}
	}
	return free
}

// supply gives each company up to two others to buy from, its own town first.
// Nothing in a world depends on these: an outage does not travel along them.
func supply(seed uint64, cos []*company) {
	for _, c := range cos {
		for _, tag := range c.need {
			s := gen.NewStream(seed, c.ID, "city:buys", tag)
			var near, far []*company
			for _, o := range cos {
				if o.gives != tag || o == c {
					continue
				}
				if o.Town == c.Town {
					near = append(near, o)
				} else {
					far = append(far, o)
				}
			}
			from := near
			if len(near) == 0 || len(far) > 0 && s.Chance(0.25) {
				from = far
			}
			if len(from) > 0 {
				o := from[int(s.Float64()*float64(len(from)))]
				c.Buys = append(c.Buys, link{To: o.ID, For: tag})
			}
		}
	}
}

func townName(off int) string {
	if p, ok := places[off]; ok {
		return p.name
	}
	return fmt.Sprintf("UTC%+d", off)
}

// The map is the whole globe in Mollweide's projection: an ellipse globeWidth
// map units across and half as high. It is centred on 11 E so its edge runs
// down the Bering Strait and cuts no continent. The page draws the land with
// the same projection (moll in city.js).
const (
	globeWidth = 590.0
	globeLon   = 11.0
)

// onGlobe is a place's spot in map units. Screen right is (+x, -y).
func onGlobe(lat, lon float64) (x, y float64) {
	p := lat * math.Pi / 180
	a := p
	for i := 0; i < 20 && math.Abs(lat) < 89.9; i++ {
		a -= (2*a + math.Sin(2*a) - math.Pi*math.Sin(p)) / (2 + 2*math.Cos(2*a))
	}
	dl := math.Mod(lon-globeLon+540, 360) - 180
	u, v := globeWidth/2*dl/180*math.Cos(a), -globeWidth/4*math.Sin(a)
	return v + u/2, v - u/2
}

// spread grows the globe, and every town's distance from its middle with it,
// until each pair of towns has room between them. It returns the globe's width.
// The example worlds' towns already fit.
func spread(towns []town) float64 {
	const sea = 6.0
	side := func(t town) float64 { return float64(t.N)*(blockSize+roadWidth) + roadWidth }
	k := 1.0
	for i, a := range towns {
		for _, b := range towns[i+1:] {
			apart := math.Max(math.Abs(a.X-b.X), math.Abs(a.Y-b.Y))
			k = math.Max(k, ((side(a)+side(b))/2+sea)/apart)
		}
	}
	for i := range towns {
		towns[i].X *= k
		towns[i].Y *= k
	}
	return globeWidth * k
}
