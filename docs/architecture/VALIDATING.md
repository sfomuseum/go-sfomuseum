# Validating Architecture, Public Art, Exhibition, and Wayfinding Data

`cmd/sfom-arch-validate` is a read-only command-line tool that checks parent, hierarchy, placetype, temporal, and supersession relationships across one or more SFO Museum Who's On First data repositories.

Because repositories depend on one another (for example, `publicart` and `exhibition` records are parented by `architecture` records, and `wayfinding` records reference architecture spaces), pass all related repositories together in a single run.

## Usage

```sh
go run -mod=vendor cmd/sfom-arch-validate/main.go [options] repo-path [repo-path...]
```

Example across all four `work/` repositories:

```sh
go run -mod=vendor cmd/sfom-arch-validate/main.go \
    work/sfomuseum-data-architecture \
    work/sfomuseum-data-exhibition \
    work/sfomuseum-data-publicart \
    work/sfomuseum-data-wayfinding
```

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-iterator-uri` | `repo://` | A valid `github.com/whosonfirst/go-whosonfirst/v5/iterate` URI. |
| `-format` | `text` | Output format: `text`, `json`, or `csv`. |
| `-check` | *(empty)* | Run/report only a single named check (for example `supersedes_asymmetric`). |

### Output Formats

- **`text`** — One line per finding plus a summary count grouped by check name.
- **`json`** — A JSON array of finding objects (`check`, `severity`, `id`, `repo`, `placetype`, `message`).
- **`csv`** — RFC 4180 CSV with header row `check,severity,id,repo,placetype,message` for importing into spreadsheets or scripts.

### Exit Codes

- **`0`** — No findings with severity `error` (warnings may still be present).
- **`1`** — At least one finding with severity `error`.
- **`2`** — Missing repository arguments.

---

## Validation Checks

### `duplicate_id` *(error)*

Two different GeoJSON files share the same `properties.wof:id`. The first record seen is kept for downstream checks and the duplicate is reported.

```
176/359/502/3/1763595023.geojson  ──► wof:id = 1763595023
186/346/816/3/1863468163.geojson  ──► wof:id = 1763595023  (conflict!)
```

### `missing_parent` *(warning)*

`properties.wof:parent_id` (when `> 0`) is not present in the loaded repositories. This is a warning rather than an error because top-level records often point to external core Who's On First records (such as the SFO campus ID `102527513`).

### `hierarchy_parent_mismatch` *(error)*

`properties.wof:parent_id` is positive and `properties.wof:hierarchy` is present, but the `parent_id` value does not appear anywhere inside `wof:hierarchy`.

```
Record 200
  wof:parent_id: 100
  wof:hierarchy: [{"terminal_id": 999, "gallery_id": 200}]   ◄── 100 is missing!
```

### `hierarchy_stale` *(error)*

The parent record is loaded, and at least one key in the parent's `wof:hierarchy[0]` is either missing from the child's `wof:hierarchy[0]` or has a different ID.

```
Parent 100: { "campus_id": 10, "terminal_id": 100 }
Child  200: { "campus_id": 10, "terminal_id": 999 }   ◄── expected 100, got 999
```

### `placetype_unknown` *(warning)*

A record's `properties.sfomuseum:placetype` is not defined in the merged SFO Museum + core WOF placetype specification (`placetypes/placetypes.json`).

### `placetype_invalid` *(error)*

Both the child and parent have known `sfomuseum:placetype` values, but the parent's placetype is not an allowed ancestor of the child's placetype in the specification (for example, `building` parented by `terminal`, which is inverted).

### `supersedes_missing` *(warning)*

An ID listed in `wof:supersedes` or `wof:superseded_by` is not present in the loaded repositories.

### `supersedes_asymmetric` *(error)*

Supersession pointers must be symmetric in both directions:

```
Valid:
  [A] ── wof:superseded_by: [B] ──► [B]
  [A] ◄── wof:supersedes: [A]   ─── [B]

Asymmetric (error):
  [A] ── wof:superseded_by: [B] ──► [B]
  [A]     wof:supersedes: []    ✗   [B]
```

### `supersedes_cycle` *(error)*

Following `wof:superseded_by` links forms a cycle (detected via three-color depth-first search):

```
[A] ── superseded_by ──► [B] ── superseded_by ──► [C]
 ▲                                                 │
 └──────────────── superseded_by ──────────────────┘
```

### `is_current_inconsistent` *(error)*

A record is still marked `mz:is_current: 1` even though it is deprecated (`edtf:deprecated` is non-empty) or has already been superseded (`wof:superseded_by` is non-empty).

### `active_child_inactive_parent` *(error)*

A current, non-deprecated child (`mz:is_current: 1`) points to a parent record that is deprecated or no longer current (`mz:is_current: 0`).

```
[Parent 100]  mz:is_current = 0   (inactive / ceased)
      ▲
      │ wof:parent_id
[Child  200]  mz:is_current = 1   (still marked active!)
```

### `lineage_multiple_heads` / `lineage_multiple_tails` *(error)*

Because a single logical exhibition (`sfomuseum:exhibition_id`) or public artwork (`sfomuseum:object_id`) may span multiple architectural phase shifts, its non-deprecated WOF records should form a **single linked list**: one head (no `wof:supersedes`) and one tail (no `wof:superseded_by`).

```
Valid lineage (exhibition:1234):
  [WOF 101] ──► [WOF 102] ──► [WOF 103]
   (head)                       (tail)

Broken lineage (multiple heads & tails):
  [WOF 101] ──► [WOF 102]
  [WOF 201] ──► [WOF 202]    ◄── disconnected!
```

## Notes

- Alternate geometry files (`-alt-*.geojson`) and editor backup files ending in `~` are skipped during loading.
- Findings are sorted deterministically by `check`, `repo`, `id`, and `message` so diffs between runs are easy to inspect.
- To export a spreadsheet of one specific check:
  ```sh
  go run -mod=vendor cmd/sfom-arch-validate/main.go \
      -format csv \
      -check supersedes_asymmetric \
      work/sfomuseum-data-architecture \
      work/sfomuseum-data-exhibition \
      work/sfomuseum-data-publicart \
      work/sfomuseum-data-wayfinding > asymmetric.csv
  ```
