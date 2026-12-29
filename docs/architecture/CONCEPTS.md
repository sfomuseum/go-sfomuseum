# Architecture Package Concepts

The `architecture` package models the physical layout of San Francisco International Airport (SFO) across time using Who's On First (WOF) style records. It provides two complementary views of the same underlying data:

1. **Temporal lookups** (`galleries`, `gates`, `terminals`) — Answer *"which gate, gallery, or terminal did this code refer to today, or on a specific historical date?"*
2. **Campus hierarchy** (`campus`) — Answer *"what is the structural tree of the SFO complex at a point in time, from terminals down to boarding areas, gates, galleries, and amenities?"*

## Why Time Matters (Phase-Change Versioning)

Airport spaces are constantly renamed, remodeled, merged, and replaced. SFO Museum models every passenger-facing "phase change" (such as opening or closing a terminal or boarding area) as a **new `Complex` record and a new record for every descendant**—even spaces that did not physically change (for example, Terminal 3 has five separate records covering 1981–2011).

This introduces extra records, but follows the trade-off that it is *easier to stitch discrete linked records together than to pull apart imperfect combined data*. Each incarnation carries:

- An **EDTF inception date** (`edtf:inception`) and **cessation date** (`edtf:cessation`).
- An existential flag (`mz:is_current`) indicating whether that record is currently active (`1`) or historical (`0`).
- A **Who's On First ID** (`wof:id`) uniquely identifying that specific incarnation.
- `wof:supersedes` and `wof:superseded_by` pointers forming a historical linked list.

This model supports two distinct query shapes:

1. **Across time** — *"Everything in the terminal now called T3"* (walk the `supersedes` linked list or query across matching codes).
2. **At a point in time** — *"Only photos from a specific instantiation of T3"* (query by exact `wof:id` or filter by EDTF date).

## WOF and `sfomuseum:placetype`

Because Who's On First keeps its core placetypes broad and reusable across buildings, SFO Museum pairs generic optional WOF placetypes with domain-specific `sfomuseum:placetype` display labels:

| Who's On First `wof:placetype` | `sfomuseum:placetype` |
| --- | --- |
| `wing` | `terminal` |
| `concourse` | `boardingarea` or `commonarea` |
| `arcade` | `observationdeck` |
| `enclosure` | `gallery` |
| `installation` | `exhibition` |

## Naming Conventions

`wof:name` holds a single default 7-bit ASCII English name. Alternate, historical, abbreviation, and translated names use RFC 5646 `name:`-prefixed properties (such as `name:eng_x_preferred` and `name:eng_x_variant`), which is why `architecture/terminals` indexes both `PreferredNames` and `VariantNames`.

## Boundary Disambiguation on Dates

When a space is remodeled on date `D`, the old record may have `edtf:cessation = D` and the new record may have `edtf:inception = D`. An inclusive range check matches *both*. In `galleries`, ties are resolved in order:

1. Prefer records marked `mz:is_current == 1`.
2. Otherwise, prefer records whose `edtf:inception` equals the queried date.

## The Lookup Registry Pattern

The top-level `architecture` package defines a minimal, non-generic `Lookup` interface (`Find` and `Append`) backed by an `aaronland/go-roster/v2` URI registry. Subpackages register themselves by scheme during `init()`:

- `galleries://`
- `gates://`
- `terminals://`

Each lookup supports three data sources selected by URI host:

- **Embedded** (default, e.g., `galleries://`) — Reads precompiled JSON bundled via Go's `embed.FS` in `architecture/data`.
- **GitHub** (e.g., `galleries://github`) — Fetches the latest compiled JSON over HTTP from GitHub.
- **Iterator** (e.g., `galleries://iterator?uri=...&source=...`) — Compiles records at runtime from a WOF data repository using `go-whosonfirst/v5/iterate`.

## The Campus Tree (`architecture/campus`)

While lookups are flat code-to-record indexes, `architecture/campus` models the airport as a typed tree of `Element` nodes rooted at a `Campus` or `Complex`:

```
Campus
 ├── Complex (e.g., SFO Terminal Complex)
 │    └── Terminal
 │         ├── BoardingArea
 │         │    ├── Gate
 │         │    ├── Checkpoint
 │         │    ├── Gallery
 │         │    ├── PublicArt
 │         │    ├── ObservationDeck
 │         │    │    ├── PublicArt
 │         │    │    └── Gallery
 │         │    └── Museum
 │         │         ├── PublicArt
 │         │         └── Gallery
 │         └── CommonArea
 │              ├── Gate
 │              ├── Checkpoint
 │              ├── Gallery
 │              ├── PublicArt
 │              ├── ObservationDeck
 │              │    ├── PublicArt
 │              │    └── Gallery
 │              └── Museum
 │                   ├── PublicArt
 │                   └── Gallery
 ├── Garage
 │    └── PublicArt
 ├── Hotel
 │    └── PublicArt
 └── PublicArt
```

Every node implements `Element` (`Id`, `AltId`, `Placetype`, `Walk`, `AsTree`), allowing generic traversal, indented text rendering, GeoJSON layer export grouped by placetype, and building alternate-ID lookup maps (`sfo:id` → `wof:id`).

## Supersession

A `Complex` record can evolve over time through Who's On First `supersedes` relationships. Starting from a known anchor (`FIRST_SFO_COMPLEX`, ID `1159396329`), `DeriveComplex` can walk the `supersedes` chain in SQLite to locate the most recent active terminal complex without hardcoding its latest ID.
