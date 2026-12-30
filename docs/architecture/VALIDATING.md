# Validating Architecture, Public Art, Exhibition, and Wayfinding Data

`cmd/sfom-arch-validate` checks parent, hierarchy, placetype, current status and supersession relationships across one or more SFO Museum Who's On First repositories. It is **read-only by default**. The only automatic correction is changing `mz:is_current` from `1` to `0` under the conditions below.

Because repositories depend on one another (for example, `publicart` and `exhibition` records are parented by `architecture` records, and `wayfinding` records reference architecture spaces), pass all related repositories together in a single run.

## Usage

```sh
go run cmd/sfom-arch-validate/main.go [options] repo-path [repo-path...]
```

Example including the local selection of core Who's On First records:

```sh
go run cmd/sfom-arch-validate/main.go \
    work/sfomuseum-data-architecture \
    work/sfomuseum-data-exhibition \
    work/sfomuseum-data-publicart \
    work/sfomuseum-data-wayfinding \
    work/sfomuseum-data-whosonfirst
```

### Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-iterator-uri` | `repo://` | A valid `github.com/whosonfirst/go-whosonfirst/v5/iterate` URI. |
| `-format` | `text` | Output format: `text`, `json`, or `csv`. |
| `-check` | *(empty)* | Restrict the report, exit status and eligible corrections to a named check. All checks still run. |
| `-fix` | `false` | Plan eligible corrections. |
| `-dry-run` | `true` | Preview the plan. Writing requires both `-fix` and `-dry-run=false` and the local `repo://` iterator. |

### Output Formats

- **`text`** — One line per finding plus a summary count grouped by check name.
- **`json`** — A JSON array of findings (`check`, `severity`, `id`, `repo`, `message`, and, when applicable, `placetype` and `controlled`).
- **`csv`** — CSV with header row `check,severity,controlled,id,repo,placetype,message`.

`[CONTROLLED]` means the record lists the property being checked in `wof:controlled`. The declaration may reflect an editorial decision. It does not hide the finding. Plans and write progress go to standard error, separate from the report.

### Exit Codes

- **`0`** — No findings with severity `error` (warnings may still be present).
- **`1`** — A reported error or a failure to load, validate or write.
- **`2`** — Missing repository arguments, unknown check or invalid flag or format.

## Reviewing and applying corrections

Preview first, using the same repositories for review and application:

```sh
go run ./cmd/sfom-arch-validate -fix -check is_current_inconsistent \
    work/sfomuseum-data-architecture work/sfomuseum-data-exhibition
```

The preview lists each eligible record, the change and the evidence. The report still describes the original data, so a preview can exit with an error even when it proposes a correction. To apply the plan, repeat the command with `-dry-run=false` before the repository paths. `-fix -check hierarchy_stale`, for example, cannot change anything.

A current record must have a matching top-level ID, a unique and consistent identity in the loaded sources, no parent or supersession cycle and no control on `mz:is_current`. It must also meet one of these conditions:

1. `edtf:deprecated` is a complete `YYYY-MM-DD` date no later than today in UTC. This is independent evidence. A non-empty but uncertain, incomplete or future date requires review.
2. With no deprecation value, the record names exactly one successor. That successor must be loaded, uniquely identified, outside cycles, not deprecated and explicitly list the original ID in `wof:supersedes`. No other loaded record may claim to supersede it.

An absent reciprocal link does not say which record is wrong. The tool never adds one, copies a hierarchy or derives current status from a parent, an event date or a cessation date. A filtered report cannot remove a cycle or identity conflict from the safety checks.

Use a clean checkout with no concurrent writers. The command checks the contents of the target and any supporting successor against their loaded versions. It replaces each regular file by renaming a temporary file in the same directory, preserving permission bits and leaving all other JSON, including `wof:lastmodified`, alone. This is **not a transaction across files**. On failure the command reports how many writes completed; inspect the diff before retrying. After successful writes it reloads all sources and reports remaining findings. A newly inactive parent can, for example, expose an active child.

## What the graph knows

The [graph package](https://github.com/whosonfirst/go-whosonfirst/tree/main/graph) keeps every principal document, including its source, iterator path and declared repository. `Records(id)` can return zero, one or several documents. `Children(id)` follows explicit direct parents; `Members(id)` finds documents that mention the ID in any hierarchy, once per document, excluding self-references. A feature with multiple locations may appear in `Members` without being a direct child. `wof:belongsto` remains a separate declaration.

Use `graph.New` and `Add` for individual feature bodies, or `graph.Load` for iterator sources. The validator uses the load callback to read museum placetypes and institutional identifiers before the raw bytes are discarded. The graph itself does not decide which source is authoritative, which placetypes can be parents or which properties may be edited.

---

## Validation Checks

### `duplicate_id` and `id_mismatch`

Different sources declaring different repositories but agreeing on the indexed record fields and museum identifiers produce a duplicate warning. Other duplicates are errors. Conflicting copies are not resolved by input order. Neither kind of duplicate is eligible for correction.

`id_mismatch` is an error when a supplied top-level ID or local repository filename disagrees with `properties.wof:id`. Compare [the exhibition file named 1763595023](https://github.com/sfomuseum-data/sfomuseum-data-exhibition/blob/main/data/176/359/502/3/1763595023.geojson) with [the file named 1863468163](https://github.com/sfomuseum-data/sfomuseum-data-exhibition/blob/main/data/186/346/816/3/1863468163.geojson). In the snapshot examined, both claimed the same ID:

```
176/359/502/3/1763595023.geojson  ──► wof:id = 1763595023
186/346/816/3/1863468163.geojson  ──► wof:id = 1763595023  (conflict!)
```

### `missing_parent` *(warning)*

The declared parent is absent from the loaded sources. This is a warning because the selection may be incomplete. Zero is Earth, not a missing value. Absent and negative parent values do not create direct edges.

### `parent_cycle` *(error)*

Following direct parents returns to the starting ID. Every participant is reported, including a feature naming itself. Hierarchy self-identifiers are not parent edges.

### `hierarchy_parent_mismatch` *(error)*

A nonnegative direct parent appears in none of the child's populated hierarchy array entries. It need not appear in every entry.

```
Record 200
  wof:parent_id: 100
  wof:hierarchy: [{"terminal_id": 999, "gallery_id": 200}]   ◄── 100 is missing!
```

### `hierarchy_stale` *(error)*

For each child hierarchy, no single parent hierarchy has all its keys and values in that child entry. Extra child keys are fine. The report shows the differences from a parent entry with the fewest differences. It does not mix keys from separate contexts or assume that array positions correspond.

```
Parent 100: { "campus_id": 10, "terminal_id": 100 }
Child  200: { "campus_id": 10, "terminal_id": 999 }   ◄── expected 100, got 999
```

### `hierarchy_role_collision` *(warning)*

If the differences are entirely keys identifying the child itself, the tool reports a warning instead. For example, a parent may identify itself as both `arcade_id` and `venue_id`. A child can retain that `arcade_id` while using its own ID for `venue_id`. Copying the parent's values would erase the child's identity.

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

The graph follows both declarations from older to newer. If A names B as its successor and B names A as its predecessor, they describe one direction, not a cycle. A one-sided declaration can still complete a cycle. Every member of each mutually reachable group is reported, including self-links:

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

For each exhibition (`sfomuseum:exhibition_id`) or public artwork (`sfomuseum:object_id`), the validator flags multiple non-deprecated records without predecessors or multiple records without successors. These are museum review rules, not a general requirement that Who's On First histories be linear.

```
Valid lineage (exhibition:1234):
  [WOF 101] ──► [WOF 102] ──► [WOF 103]
   (head)                       (tail)

Broken lineage (multiple heads & tails):
  [WOF 101] ──► [WOF 102]
  [WOF 201] ──► [WOF 202]    ◄── disconnected!
```

### `lineage_disconnected` *(warning)*

One head and one tail do not prove connectedness: a separate cycle has neither. The validator checks whether the loaded non-deprecated records for the same logical key connect through either declaration, ignoring direction. A missing or deprecated intermediate phase can explain a gap. The tool does not infer a replacement edge or equate a phase's lifetime with the exhibition's dates.

## Notes

- Alternate geometry files (`-alt-*.geojson`) and editor backup files ending in `~` are skipped during loading.
- Findings are sorted deterministically by `check`, `repo`, `id`, and `message` so diffs between runs are easy to inspect.
- To export a spreadsheet of one specific check:
  ```sh
  go run cmd/sfom-arch-validate/main.go \
      -format csv \
      -check supersedes_asymmetric \
      work/sfomuseum-data-architecture \
      work/sfomuseum-data-exhibition \
      work/sfomuseum-data-publicart \
      work/sfomuseum-data-wayfinding > asymmetric.csv
  ```
