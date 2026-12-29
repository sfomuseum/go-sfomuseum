# How SFO Museum Placetypes Work

Who's On First (WOF) defines a small, deliberately generic set of geographic placetypes—things like `continent`, `country`, `region`, `locality`, `campus`, `building`, and `venue`, plus optional indoor types like `wing`, `concourse`, `arcade`, `enclosure`, and `installation`.

That generality is great for comparing places across the entire planet, but it is awkward for describing an airport museum. Saying a gallery is an `enclosure` inside a `concourse` inside a `wing` is technically accurate, yet nobody at an airport talks that way.

## Two Layers of Placetypes

Every SFO Museum record carries **two** placetype properties:

1. **`wof:placetype`** — A standard Who's On First placetype (generic, interoperable with WOF tools and databases).
2. **`sfomuseum:placetype`** — The SFO Museum-specific label used for display, validation, and campus modeling.

The mapping between them is maintained as `sfomuseum:concordances.wof:placetype` in the upstream `sfomuseum-placetypes` repository:

| `sfomuseum:placetype` | Equivalent `wof:placetype` |
| --- | --- |
| `airport` | `campus` |
| `terminal` | `wing` |
| `boardingarea` / `commonarea` | `concourse` |
| `observationdeck` / `airtrain` | `arcade` |
| `gallery` | `enclosure` |
| `exhibition` | `installation` |
| `gate` / `museum` / `publicart` | `venue` |
| `garage` / `hotel` | `building` |
| `runway` / `taxiway` | `custom` |

This lets SFO Museum keep its own meaningful vocabulary (`gallery`, `boardingarea`, `observationdeck`) while remaining compatible with the broader WOF ecosystem.

## Placetype Roles

Every placetype—core WOF or SFO Museum—is assigned one of three roles:

- **`common`** — Core hierarchy levels that tools expect to find regularly (e.g., `continent`, `country`, `region`, `locality`, `airport`, `terminal`, `gallery`).
- **`common_optional`** — Widely used levels that are not guaranteed to exist everywhere (e.g., `county`, `campus`, `building`, `venue`, `gate`).
- **`optional`** — Specialized or project-specific types that only appear when needed (e.g., `wing`, `concourse`, `arcade`, `enclosure`, `installation`, `waypoint`, `rail`).

Roles govern how ancestor and descendant queries walk the graph—for example, point-in-polygon hierarchy resolution walks `parent` links across roles to find the most specific matching ancestor.

## How the Specification Is Loaded

In Go, `placetypes.SFOMuseumPlacetypeSpecification()` (`placetypes/specification.go`):

1. Opens the embedded `placetypes/placetypes.json` via `//go:embed`.
2. Loads the core WOF specification via `go-whosonfirst/v5/placetypes.DefaultWOFPlacetypeSpecification()`.
3. Parses `placetypes.json` into a `*WOFPlacetypeSpecification`.
4. Calls `sfom_spec.AppendPlacetypeSpecification(core_spec)` to merge the core WOF types into the SFO Museum specification.

Because `placetypes/placetypes.json` only stores `id`, `name`, `role`, and `parent`, merging with `core_spec` allows SFO Museum placetypes to reference core WOF parent IDs (like `102312327` for `building` or `102312331` for `locality`) without duplicating the entire core WOF specification.

---

## WOF Custom Placetype Specifications

`go-whosonfirst/v5/placetypes` supports plugging in custom placetype definitions (like `sfomuseum://`) without modifying the core WOF package.

### The `Definition` Interface

A custom specification implements `placetypes.Definition`:

- `Specification() *WOFPlacetypeSpecification` — returns the merged placetype graph.
- `Property() string` — returns the GeoJSON property holding the custom placetype name (for SFO Museum, `"sfomuseum:placetype"`).
- `URI() string` — returns the URI used to instantiate the definition.

In `placetypes/sfomuseum.go`, `SFOMuseumDefinition` implements this interface and registers itself in `init()` with:

```go
wof_placetypes.RegisterDefinition(ctx, "sfomuseum", NewSFOMuseumDefinition)
```

Once registered, callers anywhere in the WOF toolchain can request the definition by URI:

```go
def, err := wof_placetypes.NewDefinition(ctx, "sfomuseum://")
```

### Format of a Specification Entry

Each entry in `placetypes.json` is keyed by its stringified numeric ID and carries four fields:

```json
"2064696249": {
  "id": 2064696249,
  "name": "observationdeck",
  "role": "common",
  "parent": [1175747237, 1175747243, 1175747235]
}
```

- **`id`** — Permanent unique numeric ID (no semantics encoded in the number).
- **`name`** — Value expected in the custom property (e.g., `sfomuseum:placetype`).
- **`role`** — One of `common`, `common_optional`, or `optional`.
- **`parent`** — Ordered list of allowed direct parent placetype IDs (which may be other custom IDs or core WOF IDs).

### Updating the Specification (`make placetypes-spec`)

1. Update the source JSON files in `sfomuseum-placetypes/placetypes/` (which also hold `sfomuseum:concordances` and display labels).
2. Run `make placetypes-spec`, which executes:
   ```makefile
   placetypes-spec:
   	cp placetypes/placetypes.json dist/placetypes.json.last
   	go run cmd/sfom-placetypes-compile-spec/main.go > dist/placetypes.json.tmp
   	cp dist/placetypes.json.tmp dist/placetypes.json
   	go run -mod=vendor cmd/sfom-placetypes-render-spec/main.go -cluster source -path docs/placetypes/placetype.png
   ```
   This backs up the existing `placetypes/placetypes.json` to `dist/placetypes.json.last`, compiles the spec to `dist/placetypes.json`, and renders the visualization to `docs/placetypes/placetype.png`.
3. Copy `dist/placetypes.json` to `placetypes/placetypes.json` when ready to commit, then run `go test ./placetypes`.

Note that `placetypes/record.go` defines `SFOMuseumPlacetypeRecord` with `Concordances` (`sfomuseum:concordances`) for reading those source files, while the compiled `placetypes/placetypes.json` keeps only the core `WOFPlacetype` fields.

## Source Repositories

The compiled JSON specifications used in Go are derived from two standalone data repositories:

| Repository | Purpose | Contents |
| --- | --- | --- |
| [`whosonfirst/whosonfirst-placetypes`](https://github.com/whosonfirst/whosonfirst-placetypes) | Authoritative core Who's On First placetypes (`common`, `common_optional`, `optional`) | Individual JSON definitions in `placetypes/` (`continent`, `country`, `region`, `locality`, `campus`, `building`, `venue`, `wing`, `concourse`, `arcade`, `enclosure`, `installation`, etc.) |
| [`sfomuseum/sfomuseum-placetypes`](https://github.com/sfomuseum/sfomuseum-placetypes) | Authoritative SFO Museum placetypes and their WOF concordances | Individual JSON definitions in `placetypes/` (`airport`, `terminal`, `boardingarea`, `commonarea`, `observationdeck`, `gallery`, `exhibition`, `gate`, `museum`, `publicart`, `garage`, `hotel`, `airtrain`, `rail`, `waypoint`, etc.) with `sfomuseum:id`, `sfomuseum:label`, `sfomuseum:role`, `sfomuseum:parent`, and `sfomuseum:concordances.wof:placetype` |

In Go, those repositories feed into:

- **`github.com/whosonfirst/go-whosonfirst/v5/placetypes`** — embeds the compiled core WOF specification loaded by `DefaultWOFPlacetypeSpecification()`.
- **`github.com/sfomuseum/go-sfomuseum/v2/placetypes`** — embeds the compiled `placetypes/placetypes.json` and merges it with the core WOF specification via `SFOMuseumPlacetypeSpecification()`.

When adding or changing an SFO Museum placetype, update `sfomuseum/sfomuseum-placetypes` first so the upstream source of truth and `sfomuseum:concordances` stay in sync with `placetypes/placetypes.json`.
