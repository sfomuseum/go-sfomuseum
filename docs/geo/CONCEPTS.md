# Geo Package Concepts

The `geo` package manages spatial data for SFO Museum collection records stored in Who's On First (WOF) style GeoJSON. It models **where a museum object is connected to places** without losing the distinction between *an object itself* and *the media representing it*.

## Subjects and Depictions

Every operation in `geo` separates records into two roles:

- **Subject** — The underlying "thing" in the collection (for example, a photograph album, postcard, flight cover, or museum object). A subject can have zero or more depictions.
- **Depiction** — A piece of media that represents a subject (typically a digitized image). A depiction points back to its subject via `wof:parent_id`.

```
Subject (Object 500)
 ├── Depiction (Image 1001)  ──► geotag / georeference data
 └── Depiction (Image 1002)  ──► geotag / georeference data
```

Updates always flow **bottom-up**: spatial information is recorded on a **depiction** first, and then rolled up into the **subject** by aggregating across all of that subject's depictions.

## Geotagging vs. Georeferencing

The package solves two distinct spatial problems, kept in separate property namespaces so they can coexist and be updated or removed independently:

| Concept | Question it answers | Primary input | Alternate geometry |
| --- | --- | --- | --- |
| **Geotagging** (`geotag`) | *Where was the camera standing, and what was it pointed at?* | Camera point-of-view (`Point`), field-of-view (`LineString`), angle, bearing, distance, and parent WOF IDs for camera & target | `geotag-fov` |
| **Georeferencing** (`georef`) | *Which named places does this depiction refer to?* | One or more labeled references (e.g., `sfomuseum:depicts`, `sfomuseum:flightcover_from`, `sfomuseum:flightcover_to`) mapped to WOF IDs | `georef_<label>` (one per label) |

A single record can be geotagged, georeferenced, both, or neither. When a depiction has both, geometry derivation combines the available coordinates rather than letting one silently erase the other.

## Principal Geometries vs. Alternate Geometries

Who's On First records have one principal GeoJSON file (`<id>.geojson`) and zero or more **alternate geometry** files (`<id>-alt-<label>.geojson`):

- **Alternate geometries** preserve the specific source geometry for a single concept:
  - A geotag stores its field-of-view line string in `geotag-fov`.
  - Each georeference label stores a `MultiPoint` of its referenced places' centroids in `georef_<label>`.
- **Principal geometries** act as a fast summary derived from the underlying parts:
  - A depiction's principal geometry summarizes its own geotag camera point and/or georeference points.
  - A subject's principal geometry is a `MultiPoint` (or `Point` when there is only one unique coordinate) aggregated from all of its depictions.

When a geotag or georeference is removed, its alternate geometry is not simply deleted—its record is updated/deprecated (where applicable) and the principal geometry is recomputed from whatever spatial evidence remains, falling back to a default geometry if configured.

## Ancestor Roll-Up (`belongsto`)

Both workflows compute `whosonfirst_belongsto` arrays (`geotag:whosonfirst_belongsto` and `georef:whosonfirst_belongsto`). These contain the deduplicated set of parent and ancestor Who's On First IDs pulled from the referenced places' `wof:hierarchy` values (excluding Earth). That lets downstream search and browsing index "all objects connected to California" or "all objects connected to Terminal 1" without traversing graphs at query time.

## Labels and Normalization

Georeferences are grouped by **label**—a semantic relationship such as `sfomuseum:flightcover_from` or `sfomuseum:depicts`. Because labels may contain colons, spaces, or uppercase characters that are awkward in filenames, `geo` derives a normalized **alternate geometry label** prefixed with `georef_` (lowercased, with non-alphanumerics collapsed to single underscores). For example:

- `sfomuseum:flightcover_from` → `georef_sfomuseum_flightcover_from`

## Readers, Writers, and Echoing Results

SFO Museum stores depictions, subjects, and reference places in separate WOF-style repositories (local disk repos, S3/blob stores, or GitHub). Instead of assuming a single database, every operation accepts separate `Reader` instances and writer URIs.

Because writers may target remote systems (including GitHub commits and pull requests) where reading back immediately isn't possible, `geo` captures a copy of the formatted subject and depiction GeoJSON as it is written and returns both—plus any updated alternate geometries—as a single GeoJSON `FeatureCollection`.

## GitHub Actions as Writer Metadata

When writing to `githubapi://` or `githubapi-pr://` URIs, updates automatically attach structured commit messages, branch names, PR titles, and descriptions identifying:

- **Who** ran the update (`Author`)
- **What** operation ran (`geotag` or `georeference`)
- **Which** Who's On First ID was updated
