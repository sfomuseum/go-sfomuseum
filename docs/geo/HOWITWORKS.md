# How the Geo Package Works

This document explains how the pieces of `geo/` fit together during geotagging, georeferencing, and subject recompilation workflows.

## High-Level Data Flow

Every workflow follows the same pattern: load the target depiction and its parent subject from separate readers, compute property and geometry updates, write the formatted records through a dual-output writer wrapper, and return a GeoJSON `FeatureCollection` containing the updated records.

```
                         ┌────────────────────────┐
                         │  cli / lambda (geo/app)│
                         └───────────┬────────────┘
                                     │
                                     ▼
                ┌────────────────────────────────────────┐
                │   geo/geotag       geo/georeference    │
                │   Add / Remove     Add / Remove /      │
                │                    RecompileSubject    │
                └──┬──────────────┬───────────────────┬──┘
                   │              │                   │
          read     ▼              ▼  derive           ▼  write
        ┌──────────────┐  ┌──────────────┐   ┌──────────────────┐
        │ go-reader/v2 │  │ geo/geometry │   │   geo/writers    │
        │  - Depiction │  │ geo/alt      │   │  - Principal wr  │
        │  - Subject   │  └──────────────┘   │  - In-memory buf │
        │  - WOF / SFO │                     │  (+ geo/github)  │
        └──────────────┘                     └────────┬─────────┘
                                                      │
                                                      ▼
                                         GeoJSON FeatureCollection
                                         [subject, depiction, alt...]
```

## Workflow 1: Adding a Geotag

Implemented in `geo/geotag/add.go` (`AddGeotagDepiction`):

1. **Create writers** via `geo/writers.CreateWriters`, which optionally annotates `githubapi://` or `githubapi-pr://` URIs with commit/PR metadata using `geo/github.UpdateWriterURI`.
2. **Load records** — Read the depiction (`depiction_id`) and its parent subject (`wof:parent_id`), plus the camera and target parent WOF records.
3. **Update subject properties and geometry** —
   - Add `depiction_id` to `properties.geotag:depictions`.
   - Load every other depiction listed on the subject to gather their camera coordinates, `geotag:whosonfirst_camera` IDs, and `geotag:whosonfirst_target` IDs.
   - Build a `MultiPoint` from all unique camera coordinates and merge `geotag:whosonfirst_belongsto`, `geotag:whosonfirst_camera`, and `geotag:whosonfirst_target`.
   - Export and write the subject through `SubjectMultiWriter`.
4. **Update depiction properties and geometry** —
   - Record camera/target lat/lon, angle, bearing, distance, `geotag:subject`, parent IDs, and `geotag:whosonfirst_belongsto`.
   - Set the depiction's geometry from the camera point-of-view.
   - Export and write the depiction through `DepictionMultiWriter`.
5. **Write alternate geometry (`geotag-fov`)** — Format the field-of-view `LineString` as a `WhosOnFirstAltFeature`, strip any top-level `bbox`, and write it with `DepictionWriter`.
6. **Return the result** — Flush the in-memory writer buffers into a `FeatureCollection` containing the updated subject, depiction, and alternate geometry.

## Workflow 2: Removing a Geotag

Implemented in `geo/geotag/remove.go` (`RemoveGeotagDepiction`):

1. Read the depiction and subject records.
2. Delete geotag properties from the depiction and remove `depiction_id` from the subject's `geotag:depictions`.
3. Recompute each record's principal geometry using `DeriveGeometryForDepiction` / `DeriveGeometryForSubject` (preserving any remaining georeference points or other geotagged depictions, and falling back to `DefaultGeometry` if nothing remains).
4. Deprecate/update the `geotag-fov` alternate geometry if present.
5. Write and return the updated `FeatureCollection`.

## Workflow 3: Assigning or Removing Georeferences

Implemented in `geo/georeference/assign.go` (`AssignReferences`), wrapped by `AddReferences` (`add.go`) and `RemoveAllReferences` (`remove.go`):

1. **Per-reference alternate geometries** — For each `*Reference` passed in:
   - Derive a normalized alternate label prefixed with `georef_`.
   - Compute a `MultiPoint` from the referenced WOF IDs' centroids using `geo/geometry.DeriveMultiPointFromIds`.
   - Write an alternate geometry file (`<depiction_id>-alt-<alt_label>.geojson`).
2. **Update depiction** — Assign `georef:depicted` (label → IDs), `georef:whosonfirst_belongsto`, `georef:subject`, `georef:lastmodified`, `src:geom`, and a principal `MultiPoint` combining all reference points.
3. **Update subject** — Aggregate `georef:depictions`, `georef:depicted`, `georef:whosonfirst_belongsto`, and the combined `MultiPoint` geometry across the subject's depictions.
4. Calling `AssignReferences` with zero references (i.e., `RemoveAllReferences`) clears the depiction's georeferences and updates the subject accordingly.

## Workflow 4: Recompiling a Subject

Implemented in `geo/georeference/subject.go` (`RecompileGeorefencesForSubject`):

When a subject's depictions change out-of-band (or during bulk maintenance), `RecompileGeorefencesForSubject` walks `properties.millsfield:images` on the subject, loads each depiction (or substitutes an entry from `opts.SkipList` when in-flight edits haven't been persisted yet), aggregates `georef:depicted`, `georef:depictions`, `georef:whosonfirst_belongsto`, and rebuilds the subject's principal geometry. It returns `(hasChanged, updatedBody, error)`.

## Why `geo/writers` Uses Two Writers per Target

`go-whosonfirst/v5/writer.WriteBytes` formats and exports principal WOF features, but does not handle alternate geometry files. To return updated records cleanly without re-reading from remote storage, `geo/writers.CreateWriters` wraps each target in:

- **`DepictionWriter` / `SubjectWriter`** — Writes directly to the configured destination (used for alternate geometry files).
- **`DepictionMultiWriter` / `SubjectMultiWriter`** — Fans each write out to both the destination writer and a local `bytes.Buffer` backed by `writer.NewIOWriterWithWriter`.

At the end of an operation, `writers.AsFeatureCollection()` flushes those buffers and unmarshals the written subject and depiction into a GeoJSON `FeatureCollection`.

## Application Wrappers (`geo/app/`)

The `geo/app/` packages adapt the core library functions to runnable commands:

- `geo/app/geotag/add` and `geo/app/geotag/remove` support both `cli` and AWS `lambda` modes and load flags from `SFOMUSEUM_*` environment variables via `go-flags/flagset`.
- `geo/app/georeference/add`, `geo/app/georeference/remove`, and `geo/app/georeference/subject/recompile` provide flag parsing, `RunOptions`, and `RunWithOptions` entry points (currently `cli` mode).
- All app wrappers call `gh_writer.EnsureGitHubAccessToken` on both writer URIs before creating readers/writers.
