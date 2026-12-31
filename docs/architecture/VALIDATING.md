# Validating Architecture, Public Art, Exhibition, and Wayfinding Data

`cmd/sfom-arch-validate` checks parent, hierarchy, placetype, current status and supersession relationships across one or more SFO Museum Who's On First repositories. It is **read-only by default**. It can fill unambiguous gaps in an existing hierarchy and change `mz:is_current` from `1` to `0` when the record provides sufficient evidence. It does not try to fix every error it reports.

Because repositories depend on one another (for example, `publicart` and `exhibition` records are parented by `architecture` records, and `wayfinding` records reference architecture spaces), pass all related repositories together in a single run.

## Shared validator and museum rules

`sfom-arch-validate` configures the [WOF relationship validator](https://github.com/whosonfirst/go-whosonfirst/blob/main/docs/VALIDATING_RELATIONSHIPS.md). The shared library loads documents, compares their declarations and plans corrections. The shared application handles flags, reporting, writes and revalidation. The museum launcher supplies the policy. Use the museum command, not the generic command, to reproduce a museum report.

| Decision | `wof experimental validate-relationships` | `sfom-arch-validate` |
| --- | --- | --- |
| Which placetype is checked? | `wof:placetype` against the core specification | `sfomuseum:placetype` against the combined museum and core specifications |
| Can a concordance satisfy ancestry? | No | Yes, when either type is core, using the `wof:placetype` mapping |
| Is an inactive parent an error for a current child? | Warning | Error |
| Are phases grouped by institutional identifiers? | No | Exhibitions by `sfomuseum:exhibition_id`; public art by `sfomuseum:object_id` |
| Does an added ancestor also update `wof:belongsto`? | No | Yes, if the ID is nonnegative and absent |

For local development, the Go workspace must select a `go-whosonfirst/v5` checkout containing `validate/relationships`, `app/validate/relationships` and the concordance-aware placetype specification. A release predating these packages cannot build the launcher.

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
    work/wof/sfomuseum-data-whosonfirst
```

### Flags, annotated

Put all flags **before** the first source path. Go stops parsing flags at the first positional argument. For Boolean flags, use `-dry-run=false`, not `-dry-run false`. The latter makes `false` look like a directory name.

#### `-iterator-uri` (default `repo://`)

Tells the validator how to read each source. The default treats each path as a local Who's On First repository root and looks inside its `data/` directory. Pass the repository itself, not its `data/` directory. A shell pattern such as `./work/sfomuseum-data-*` expands to a list of paths before the command starts. Check what it matches: a second checkout of the same data can introduce duplicate IDs.

Other registered WOF iterators can supply records for reports and previews. An iterator can return a record without giving the validator a local file it can safely replace. For that reason **only `repo://` supports writes**. A preview describes the corrections justified by the data, not a guarantee of write access.

#### `-format` (default `text`)

Selects the report on standard output. Use `text` to read the findings in a terminal, `csv` to sort or filter them in a spreadsheet, or `json` to process them in another program. The format does not affect what is checked or changed. The repair plan, write progress and iterator logs go to standard error. Redirect them separately if you need a machine-readable report:

```sh
go run cmd/sfom-arch-validate/main.go -format csv -fix \
    ./work/sfomuseum-data-* > findings.csv 2> preview.log
```

#### `-check` (default: all checks)

Names **one** check from [Validation Checks](#validation-checks). For example, `-check hierarchy_stale` reports hierarchy differences and limits corrections to those differences. It cannot change `mz:is_current`, even on a record that also has a status error. Conversely, `-check is_current_inconsistent` leaves hierarchies alone.

Filtering changes what you see, what can be written and which findings affect the exit status. It does not turn off the other checks. For example, a duplicate ID can still block a repair even if the duplicate warning is absent from the filtered report. Selecting a report-only check with `-fix` produces an empty plan.

#### `-fix` (default `false`)

Ask the validator to prepare a list of edits. **`-fix` alone is a preview.** Each `[DRY-RUN]` line identifies a target file, the proposed values and the evidence for the change. `wof:hierarchy.0.postalcode_id` means the `postalcode_id` property in the first hierarchy entry; array positions start at zero.

Without `-check`, the plan covers both supported kinds of correction. Several findings can lead to a single file update, so the number of records in the plan can be smaller than the number of repairable findings. Without `-fix`, the validator only reports findings, even if `-dry-run=false` or `-fix-controlled` is present.

#### `-fix-controlled` (default `false`)

Give the validator permission to include otherwise eligible edits to properties named in `wof:controlled`. Think of this list as an editor's instruction not to change particular fields during routine processing. A controlled value can be incomplete, but the omission may also be intentional. Review the proposed change before overriding that instruction.

This permission applies to **all selected records**, not just the example that prompted the review. It covers `wof:hierarchy`, any required `wof:belongsto` addition and `mz:is_current`. Use `-check hierarchy_stale` if you only intend to authorize hierarchy repairs. A protected membership addition holds back its associated hierarchy edit too. The flag does not remove anything from `wof:controlled`, resolve conflicting evidence or authorize writes by itself.

#### `-dry-run` (default `true`)

Controls whether the plan is printed or applied. Leave it on to review the original data and proposed edits. Set `-dry-run=false` **together with `-fix`** to replace eligible local files. Controlled changes still require `-fix-controlled`. Each invocation reads the sources and builds a fresh plan; it does not read back a saved preview. Use the same paths and options, and avoid changing the data between review and application.

### Output Formats

Every finding has the same fields, including false flags and empty strings:

`check,severity,controlled,id,repo,placetype,message,repairable,source,path`

`repo` is the document's own `wof:repo` claim. `source` is the input you supplied and `path` is the iterator's path within it. Use those last two fields to distinguish copies of the same ID.

- **`text`** — One line of `key=value` pairs per finding. Empty strings and values containing spaces are quoted.
- **`json`** — An array of objects, with numeric IDs and Boolean flags.
- **`csv`** — A header in the order above, then one row per finding. The first eight columns retain their original positions.

All formats send the record count, error and warning totals, and counts by check to standard error. With `-check`, the record count still covers the full collection, but the totals count only the selected findings.

`controlled` answers “Does an editor protect the property being checked or a property this correction needs to change?” `repairable` answers “Does the validator have enough evidence and a supported procedure to make this correction?” Neither flag changes the severity. They are reported even without `-fix`.

| `controlled` | `repairable` | What `-fix` does |
| --- | --- | --- |
| `false` | `true` | Includes the correction in the plan. |
| `true` | `true` | Includes it only with `-fix-controlled`. |
| `false` | `false` | Leaves it for review. The evidence is insufficient or this check has no automatic correction. |
| `true` | `false` | Leaves it for review even with `-fix-controlled`. Permission does not supply missing evidence. |

### Exit Codes

- **`0`** — No findings with severity `error` (warnings may still be present).
- **`1`** — A reported error or a failure to load, validate or write.
- **`2`** — Missing repository arguments, unknown check or invalid flag or format.

## Reviewing and applying corrections

### Example: a missing postal code on an exhibition

Start with a read-only report. The second command previews ordinary repairs. The third also previews the controlled ones. Compare the two plans before deciding whether to write.

```sh
go run cmd/sfom-arch-validate/main.go -format csv -check hierarchy_stale \
    ./work/sfomuseum-data-*

go run cmd/sfom-arch-validate/main.go -check hierarchy_stale -fix \
    ./work/sfomuseum-data-*

go run cmd/sfom-arch-validate/main.go -check hierarchy_stale -fix -fix-controlled \
    ./work/sfomuseum-data-*
```

For example, [exhibition 1159160453](https://github.com/sfomuseum-data/sfomuseum-data-exhibition/blob/main/data/115/916/045/3/1159160453.geojson) named [gallery 1360516481](https://github.com/sfomuseum-data/sfomuseum-data-architecture/blob/main/data/136/051/648/1/1360516481.geojson) as its parent. In the records examined, every shared hierarchy value agreed. The gallery also listed `postalcode_id: 554784711`. The exhibition omitted that key and the corresponding membership, and explicitly controlled `wof:hierarchy`.

The report therefore reads `controlled=true, repairable=true`. Only the third command proposes both additions:

```text
wof:hierarchy.0.postalcode_id=554784711, wof:belongsto.9=554784711 (parent 1360516481)
```

This adds a key to the first hierarchy and appends a tenth membership. It does not replace the hierarchy with the gallery's version. In particular, the exhibition keeps its own `installation_id`, its existing memberships, its historical status and its `wof:controlled` declaration.

**The following command writes files.** Run it only if you approve the entire controlled preview, not just this one exhibition:

```sh
go run cmd/sfom-arch-validate/main.go -check hierarchy_stale \
    -fix -fix-controlled -dry-run=false ./work/sfomuseum-data-*
```

### How the validator chooses hierarchy additions

Each entry in `wof:hierarchy` describes one geographic context. A place can span two counties, for example. The validator considers each existing child entry separately. If the child has several entries, only entries already naming the direct parent are eligible. A location that does not name that parent might describe a different relationship.

1. Compare the child entry with each parent entry. Discard a candidate if **any** shared key has a different value. An existing value, even `-1`, is not a missing key.
2. For each remaining candidate, list just the keys absent from the child. If no candidate is compatible, or compatible candidates imply different additions, stop. The closest match printed in the diagnostic is not permission to guess. Identical proposed additions are unambiguous.
3. Add only the missing keys. Never overwrite a role, add the child's own ID as an ancestor, mix pieces of different parent entries or manufacture a new hierarchy branch.
4. Append newly introduced nonnegative IDs to `wof:belongsto` only if absent. Keep all existing values and their order. Repeated IDs are added once; negative placeholders are not memberships. This is not a general rebuild of `wof:belongsto`.

For example, if two parent entries give different counties and the child names neither, the tool cannot choose a county. If the child already names one of those counties, the other entry is ruled out. The matching entry can then supply a missing postal code.

### Current-status corrections

To preview only status changes:

```sh
go run ./cmd/sfom-arch-validate -fix -check is_current_inconsistent \
    work/sfomuseum-data-architecture work/sfomuseum-data-exhibition
```

The only status change is from numeric `mz:is_current: 1` to `0`. A controlled status requires `-fix-controlled`. The record must also meet one of these conditions:

1. `edtf:deprecated` is a complete `YYYY-MM-DD` date no later than today in UTC. This is independent evidence. A non-empty but uncertain, incomplete or future date requires review.
2. With no deprecation value, the record names exactly one successor. That successor must be loaded, uniquely identified, outside cycles, not deprecated and explicitly list the original ID in `wof:supersedes`. No other loaded record may claim to supersede it.

An absent reciprocal link does not say which record is wrong. The tool never adds one or derives current status from a parent, an event date or a cessation date.

### File safety and follow-up

The target and any supporting parent or successor must have matching top-level IDs, unique identities in the loaded sources and no parent or supersession cycle. Filtering the report or authorizing controlled edits cannot bypass these checks.

Use a clean checkout with no concurrent writers. Before writing, the command checks the contents of the target and supporting records against their loaded versions. It replaces each regular file by renaming a temporary file in the same directory, preserving permission bits and leaving unrelated JSON, including `wof:lastmodified`, alone. This is **not a transaction across files**. On failure the command reports how many writes completed; inspect the diff before retrying.

A preview reports the original findings, so it can exit with an error even when every reported problem has a proposed correction. After successful writes the validator reloads all sources and reports the remaining findings. It does not keep applying changes until the report is empty. A corrected parent may expose another missing key on a child. Review the diff and run another preview before making further changes.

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

When either placetype is a core WOF type, the validator also tries the compiled `wof:placetype` concordances. For example, the SFO Terminal Complex (`1159396321`) can have the airport (`102527513`) as its parent because `airport` maps to `campus`, an allowed parent of `building`. The mapping comes from the placetype specification, not the individual records. When both types are museum-specific, only the declared museum ancestry applies.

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
