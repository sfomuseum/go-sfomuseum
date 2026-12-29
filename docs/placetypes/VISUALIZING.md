# Visualizing the Placetype Graph

`cmd/sfom-placetypes-render-spec` turns the SFO Museum placetype specification into a PNG or JPEG diagram using Graphviz. Rather than relying on Graphviz's raw defaults (which produce wide, tangled Bezier curves), it walks through a few deliberate steps to keep the picture readable.

## Step 1: Load Both Specifications

The tool loads two specifications:

1. The **merged SFO Museum specification** (`placetypes.SFOMuseumPlacetypeSpecification()`), which contains every node and parent relationship to draw.
2. The **core Who's On First specification** (`DefaultWOFPlacetypeSpecification()`), used solely as a lookup set to tell core WOF placetypes apart from SFO Museum extensions.

It also reads `*.json` files from `-concordances-dir` (defaulting to `work/sfomuseum-placetypes/placetypes`) to extract each SFO Museum placetype's `sfomuseum:concordances.wof:placetype` mapping.

## Step 2: Build the Edge List (and Optionally Style Shortcuts)

For every placetype in the merged spec, the tool collects its direct parent links (`child -> parent`) using `spec.ParentsForRoles(pt, wof_placetypes.AllRoles())` so parents with `common_optional` or `optional` roles are never dropped. It preserves the spec's declared parent preference order:

- **Principal parent (`index 0`):** solid black (`#111827`, `penwidth=1.4`).
- **Subsequent parents (`index > 0`):** solid grey (`#9ca3af`, `penwidth=1.0`).

With `-reduce-edges=true` (the default), it performs **transitive reduction**: before keeping a direct arrow `A -> C` as a layout-constraining edge, it checks whether `C` is already reachable from `A` through a longer path (for example, `A -> B -> C`). Skipped shortcut arrows are drawn behind the main graph as pale dashed gray lines (`style=dashed, color="#d1d5db", constraint=false`) so every parent relationship remains visible without distorting the layout.

Pass `-reduce-edges=false` to draw every literal entry in each `parent` array at full weight.

## Step 3: Set Graphviz Layout Rules

The tool writes a DOT graph with explicit layout settings:

- **`rankdir=BT` (bottom-to-top):** Arrows point from child *up* to parent, which naturally places top-level types like `continent` at the top and atomic types like `gallery` and `exhibition` at the bottom.
- **`splines=ortho`:** Draws right-angle Manhattan lines instead of squiggly Bezier curves. (Alternatives: `polyline`, `spline`, `line`.)
- **`concentrate=true`:** Merges parallel line segments entering or leaving the same node so dense bundles take less space.
- **`nodesep` / `ranksep` / `pad`:** Adds breathing room horizontally (`0.90in`), vertically (`0.75in`), and around the canvas (`0.6in`) so lines and labels stay legible.

## Step 4: Group Nodes and Stack Orphans

Nodes are optionally grouped into dashed cluster boxes according to `-cluster`:

- **`source` (default):** Separates `Who's On First` core types from `SFO Museum` extensions.
- **`role`:** Groups nodes into `common`, `common_optional`, and `optional`.
- **`none`:** Places all nodes directly in the root graph.

Within `source` clusters, nodes that have **no hierarchy edges inside their own cluster** would normally be lined up by Graphviz into one very wide horizontal row. When `-stagger` is greater than `1` (default `5`), the tool chains those unconnected nodes into vertical columns using invisible edges (`style=invis`), keeping the overall diagram much closer to square without shrinking any boxes.

## Step 5: Color-Code Roles and Add a Legend

Every node box gets a thick (`penwidth=1.8`) rounded outline colored by its role:

- **`common`** — blue (`#1d4ed8`)
- **`common_optional`** — teal (`#0f766e`)
- **`optional`** — amber (`#b45309`)

A compact `Roles` legend box is added so readers can interpret the colors even when `-cluster=source` or `-cluster=none` is used.

## Step 6: Overlay WOF Concordance Links

For each concordance loaded in Step 1 (where both nodes exist in the graph), the tool adds a dotted **green** directional arrow (`style=dotted, color="#15803d", penwidth=1.2, arrowsize=0.6, constraint=false`) pointing from the SFO Museum placetype to its WOF equivalent (for example, `gallery ⇢ enclosure`, `terminal ⇢ wing`, `observationdeck ⇢ arcade`).

Setting `constraint=false` is key: Graphviz draws the dotted arrow *after* computing ranks, so concordance lines never pull nodes out of their natural hierarchy position.

## Step 7: Render to PNG or JPEG

Finally, the DOT bytes are passed to `github.com/goccy/go-graphviz` (in-process, no external `dot` binary required), rendered into a Go `image.Image`, and encoded as PNG or JPEG to `-path`.

## Example Commands

Via the Makefile target (backs up `placetypes/placetypes.json`, recompiles the spec to `dist/placetypes.json`, and renders to `docs/placetypes/placetype.png`):

```sh
make placetypes-spec
```

Default render (tidy, orthogonal, source clusters, black principal / grey secondary edges, dotted green concordance arrows, legend):

```sh
go run -mod=vendor cmd/sfom-placetypes-render-spec/main.go \
    -path docs/placetypes/placetype.png
```

Show every literal parent edge at full weight without transitive reduction:

```sh
go run -mod=vendor cmd/sfom-placetypes-render-spec/main.go \
    -cluster source \
    -reduce-edges=false \
    -path docs/placetypes/placetype.png
```

Disable concordance arrows and cluster boxes:

```sh
go run -mod=vendor cmd/sfom-placetypes-render-spec/main.go \
    -cluster none \
    -concordances-dir "" \
    -path placetypes-minimal.png
```
