# Spike: the World View

Two pages over the example worlds:

- **The world map** (`/`): every organisation in every world, as a building in
  a city on a globe, and how they trade. Question: *can someone see the whole world at
  once, and walk up to anyone in it?*
- **The incident replay** (`/incidents.html`): one world's incidents, who lost
  what, and what the organisation's own records got wrong about it.

```bash
make worldview                          # http://127.0.0.1:8441
make worldview ADDR=0.0.0.0:8441        # the same, reachable from a phone on your network
go run ./spike/worldview -out /tmp/wv   # the page and its data as static files
```

The data is computed from `spec/worlds` when the program starts, so both pages
show what this checkout generates. Fonts come from Google Fonts; without a
network the pages fall back to system fonts and still work.

## The world map

The whole globe as an oval (Mollweide), with a line for each hour of UTC
offset, and four islands on it, one per offset in the specs, because a time
zone is the only geography a world has. Each island stands on a real city in
its zone: Bogotá, London, Kinshasa, Brisbane. 95 organisations: 50 merchants,
40 tenants, the two platforms they run on (Thin Zebra and DataDoggy), the card
scheme, the identity provider and the clinic. A clock runs Monday to Sunday and
night moves across with it. A world's offset never changes, so London here does
not have summer time. Coastlines are Natural Earth's 1:110m land, which is in
the public domain, rounded to a tenth of a degree (`web/land.json`).

**Incidents.** A red banner hangs over the company whose system broke, with a
link into the replay. Time slows so that each one lasts at least 30 seconds;
the menu can turn that off. The incident itself is unchanged. On a screen 1200px
or wider the replay slides in over the right half; on a narrower one the link
opens the replay's own page. The replay gives every incident at least 40 seconds
unless the reader picks a speed.

**One clock or two.** Beside the map the replay starts synced: one clock, kept by
the replay, so pausing, scrubbing or changing speed on either side does both.
Other worlds' incidents slow it too, and quiet hours aren't skipped. "Map paused"
takes them apart: the map stands still, every car and boat included, and the
replay goes at its own pace. Syncing again brings the map to the replay's moment.
Scrubbing the map past the end of that world's run takes them apart as well.

**Themes** change the panels, labels and the page around the globe, never the
globe, the buildings, the red banner or the replay. The default matches the
replay.

**What is the world's and what is made up.** A world says little about a
generated customer: an id, a persona, an average sale, a volume per hour and
who it runs on. The map needs more than that.

| From the world | Made up here (`city.go`, `citynames.go`) |
|---|---|
| kind, persona, time zone, hourly volume, average sale | city, street, number |
| who it runs on, for which product, its retries and fallback | name and owner of a generated customer |
| the platforms' names, systems, suppliers and products | trade, and products with prices, picked to suit its average sale |
| incidents, and the share of attempts they fail | who buys supplies from whom |

The made-up half is drawn from the same seed on stream labels of its own
(`city:name`, `city:trade`, ...), so it is the same on every run and changes
nothing the generator draws. No bundle contains any of it. Every panel on the
page says which half it is showing. An outage does not travel along a supply
link, because nothing in a world depends on one.

**One week from several worlds.** The example worlds start on different
Mondays and last 48, 96 and 168 hours. The map lines them up by weekday and
runs the same generator for a full week; the hours a world declares come out
unchanged (`TestTheWeekContinuesTheWorld`). A world that does not start at
Monday 00:00 UTC is refused. The worlds stay separate: only made-up supply
links cross between them.

**Movement is for the eye.** Traffic follows how busy each company is against
its own average. One car is not one sale. Figures are what was attempted,
before outages.

Patterns borrowed (Mobbin):
[Google Maps](https://mobbin.com/screens/2df092ac-cd85-4109-8da5-2c7eca142db6)
and [Fresha](https://mobbin.com/screens/abb05e80-3e17-4903-97c1-e9f92f2c2b2b)
for a place's details in a sheet over the map, name then kind then address;
[Shell](https://mobbin.com/screens/9855ea1a-39b2-4917-81ac-8274cc8bde6d) for
search above the map and a list of addresses;
[ClassDojo](https://mobbin.com/screens/c66be27d-80e7-486c-9968-a7b3e6d51e03)
for islands as the way into separate groups.

## The incident replay

An estate-only world (vet-clinic) has no customers to replay and is left out
here, though its outages are on the map.

### What the first pass changed

The first prototype was a published page with no source in the repository. The
data is the same. The page was rebuilt around what was hard to use:

| Before | Now |
|---|---|
| Labels overlapped at the system that was failing | Each system is a card holding its own name and state; lines route between cards |
| On a phone the whole map shrank to about 3px text | The map is laid out in real pixels and runs top to bottom on a phone |
| The incident list vanished while an incident played | Incidents stay across the top, in the order they happened, with the share lost |
| The records view recoloured lines and left the reader to work out the difference | Each incident says when the company logged it, what its map implies was lost, and why it differs from the truth |
| One 48-hour timeline, where a 45-minute incident is a sliver | A scrubber for the chosen incident above a strip for the whole run; playback stops at the end of the incident |
| Amber meant both "partly failing" and "their version" | Violet is only ever what the company's own records say |
| Mouse only for systems and customers, hover only for numbers | Systems and customer groups are buttons, and what a system, line or customer says on hover is also in the details panel (the strip's hourly numbers are still hover only) |

Kept: the dark palette and typefaces, Ironbow, the retrying particles, the
heat strip, and the keys (the arrows now move one minute, ten with shift).

### Tuning the picture

**Tune** (or `U`) opens sliders that change the picture as it plays: pixel size,
colour steps, sensitivity, spread, cooling, grain, bloom and opacity for
Ironbow, and the moving dots for both views. Presets are a starting point,
"Original" being the first 6 px version. Values stay in that browser. **Copy
values** gives them as JSON, and the ones worth keeping become the defaults in
`TUNE` (`web/incidents.js`). None of it changes a number on the page.

### Two numbers to read with care

- **"Map says"** is this page following the organisation's recorded
  dependencies literally, from the broken system to where customers come in:
  recorded lines only, each at its recorded factor, an unmeasured one as total
  loss. It is not blast-radius's estimate, which does more.
- **Particles** are random samples for the eye. Every number comes from the
  run's records.

### Patterns borrowed (Mobbin)

- [Sentry](https://mobbin.com/screens/9a993b25-5aad-4f6e-bd3c-13e43457f618)
  and [Amplitude](https://mobbin.com/screens/fc244937-2653-4372-9734-98418f3d53b5):
  a replay scrubber with the events marked on it, and skipping quiet stretches.
- [Hotjar](https://mobbin.com/screens/f25b3dae-fffb-4492-a25e-902481ead9d3):
  the list of recordings stays in view while one plays.
- [Railway](https://mobbin.com/screens/d9df9c96-28f1-4732-af07-7eec727bac78)
  and [Databricks](https://mobbin.com/screens/35674f25-fede-4c71-b1ff-1e450ca90636):
  graph nodes as cards that carry their own state, with details beside.
- [Tines](https://mobbin.com/screens/e121c1fe-44f7-43a4-b339-c65af59ac469):
  choosing one thing fades whatever it does not touch.
- [Tide Guide](https://mobbin.com/screens/6f22dd30-08b6-424a-9f60-f038cceafcba):
  on a phone, the time control sits under the map at thumb height.

## Not settled

- Whether names, places, products and supply links belong in the world spec.
  They would then reach bundles, and a supply link could carry an outage.
- Whether this stays a spike or becomes `supaverse view`.
- Replaying vet-clinic, which needs the page to read `estate.json`.
