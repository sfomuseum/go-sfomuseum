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

The subject is a **summary**, not a second copy of the most recently edited image. Information flows from depictions to the subject, even when the subject is written to storage first. See [How the Geo Package Works](HOWITWORKS.md) for the order of operations and [Architecture](ARCHITECTURE.md) for implementation and testing notes.

## Geotagging vs. Georeferencing

The package solves two distinct spatial problems, kept in separate property namespaces so they can coexist and be updated or removed independently:

| Concept | Question it answers | Primary input | Alternate geometry |
| --- | --- | --- | --- |
| **Geotagging** (`geotag`) | *Where was the camera standing, and what was it pointed at?* | Camera point-of-view (`Point`), field-of-view (`LineString`), angle, bearing, distance, and parent WOF IDs for camera & target | `geotag-fov` |
| **Georeferencing** (`georef`) | *Which named places does this depiction refer to?* | One or more labeled references (e.g., `sfomuseum:depicts`, `sfomuseum:flightcover_from`, `sfomuseum:flightcover_to`) mapped to WOF IDs | `georef_<label>` (one per label) |

A single record can be geotagged, georeferenced, both, or neither. When a depiction has both, geometry derivation combines the available coordinates rather than letting one silently erase the other.

For example, consider an album with two photographs:

| Depiction | Camera location | Places depicted |
| --- | --- | --- |
| 1001 | San Francisco | Oakland, Berkeley |
| 1002 | Honolulu | Oakland |

**Why Honolulu and Oakland?** In this example, the photographer in Honolulu took a picture of a postcard showing Oakland. The geotag records where the camera was. The georeference identifies the city shown on the postcard, not a city visible from Honolulu.

The album summarizes four distinct locations. Removing the geotag from 1001 removes San Francisco, but leaves Oakland, Berkeley and Honolulu. Removing all the georeferences from 1001 **after that** removes Berkeley, but not Oakland: 1002 still depicts Oakland.

This is why simply subtracting the edited photograph's coordinates from the album is unreliable. A point can have more than one source. The same is true of shared camera parents, targets and ancestors.

## Image IDs and Place IDs

`georef:depictions` answers **which images have references?** `georef:depicted` answers **which places do they reference, and how?** Both use numeric IDs, but they point to different repositories.

For the album above, let `300` represent Oakland and `301` represent Berkeley. The relevant properties on image 1001 are:

```json
{
  "wof:parent_id": 500,
  "georef:depicted": [
    {"georef:label": "sfomuseum:depicts", "wof:depicts": [300, 301]}
  ]
}
```

The corresponding properties on album 500, before any removals, are:

```json
{
  "millsfield:images": [1001, 1002],
  "geotag:depictions": [1001, 1002],
  "georef:depictions": [1001, 1002],
  "georef:depicted": {"sfomuseum:depicts": [300, 301]}
}
```

`millsfield:images` lists the album's images, whether or not they carry spatial information. The two `:depictions` lists can overlap. The subject groups place IDs by relationship and lists Oakland only once under `sfomuseum:depicts`. To find out **which** photographs depict Oakland, consult the individual images.

## Principal Geometries vs. Alternate Geometries

Who's On First records have one principal GeoJSON file (`<id>.geojson`) and zero or more **alternate geometry** files (`<id>-alt-<label>.geojson`):

- **Alternate geometries** preserve the specific source geometry for a single concept:
  - A geotag stores its field-of-view line string in `geotag-fov`.
  - Each georeference label stores a `MultiPoint` of its referenced places' centroids in `georef_<label>`.
- **Principal geometries** act as a fast summary derived from the underlying parts:
  - A depiction's principal geometry summarizes its own geotag camera point and/or georeference points.
  - A subject's principal geometry combines the distinct coordinates contributed by its depictions. A `MultiPoint` can contain a single point, so use the properties, not the geometry type, to determine whether a record is geotagged or georeferenced.

`src:geom_alt` lists the active alternates. Removing a geotag deprecates the listed `geotag-fov` file. Removing all georeferences drops the `georef_` labels from the list; it does not delete those files from storage. A file's presence alone does not make it active.

## Fallbacks Are Not Place Associations

An image with no remaining spatial information may still need a valid geometry. A fallback supplies one without making the image georeferenced. In the album example, image 1001 can have a fallback point after both removals, but that point does not join Oakland and Honolulu on the album. The album needs its own fallback only when no image contributes a location.

## Ancestor Roll-Up (`belongsto`)

Both workflows compute `whosonfirst_belongsto` arrays (`geotag:whosonfirst_belongsto` and `georef:whosonfirst_belongsto`). These contain the deduplicated set of parent and ancestor Who's On First IDs pulled from the referenced places' `wof:hierarchy` values (excluding Earth). That lets downstream search and browsing index "all objects connected to California" or "all objects connected to Terminal 1" without traversing graphs at query time.

## Labels and Normalization

Georeferences are grouped by **label**—a semantic relationship such as `sfomuseum:flightcover_from` or `sfomuseum:depicts`. Because labels may contain colons, spaces, or uppercase characters that are awkward in filenames, `geo` derives a normalized **alternate geometry label** prefixed with `georef_` (lowercased, with non-alphanumerics collapsed to single underscores). For example:

- `sfomuseum:flightcover_from` → `georef_sfomuseum_flightcover_from`

`sfomuseum:flightcover_from` and `sfomuseum_flightcover_from` generate the same filename. Use distinct final labels, supplying an explicit `AltLabel` when necessary. To associate several places with one relationship, put their IDs in one reference rather than repeating the label.

## Readers, Writers, and Echoing Results

SFO Museum stores depictions, subjects, and reference places in separate WOF-style repositories (local disk repos, S3/blob stores, or GitHub). Instead of assuming a single database, every operation accepts separate `Reader` instances and writer URIs.

An edit destined for a GitHub pull request may not appear in the reader until the request is merged. Two parts of `geo` account for that delay:

- **During calculation**, subject recompilation can substitute an edited image's in-memory geometry and references for its stored version. Other images still contribute normally.
- **When returning results**, writers capture the formatted records locally. The caller gets the subject and depiction without reading them back from storage. Adding a geotag also returns its field of view.

## GitHub Actions as Writer Metadata

When writing to `githubapi://` or `githubapi-pr://` URIs, updates automatically attach structured commit messages, branch names, PR titles, and descriptions identifying:

- **Who** ran the update (`Author`)
- **What** operation ran (`geotag` or `georeference`)
- **Which** Who's On First ID was updated
