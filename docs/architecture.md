# Architecture

pixeltwin is a single Go binary built on the standard library only. Image
decoding uses `image`, `image/png`, `image/jpeg` and `image/gif`; the DCT,
the BK-tree and the union-find are written out in the repository.

```mermaid
flowchart LR
    D[(folder of images)] --> IX[index<br/>walk, decode, hash]
    IX --> IO[imageio<br/>decode with pixel budget,<br/>luminance grids, thumbnails]
    IO --> PH[phash<br/>aHash, dHash, pHash]
    IX --> F[(index JSON)]
    F --> IX
    IX --> AN[analysis<br/>groups, keep, edges]
    AN --> GR[group<br/>BK-tree, union-find,<br/>keep score]
    AN --> RE[report<br/>table, json, markdown]
    AN --> SV[server<br/>API, SSE, thumbnails, token]
    SV --> UI[embedded dashboard<br/>star map canvas]
    SY[synth<br/>procedural demo set] --> D
```

## Packages

| Package | Role |
|---|---|
| `internal/imageio` | Decodes PNG, JPEG and GIF after checking the header against a pixel budget (100 MP by default). Reduces an image to a luminance grid with a box filter; fast paths read the Y plane of JPEGs directly. Renders JPEG thumbnails. |
| `internal/phash` | The three 64-bit hashes. aHash: 8x8 grid, bit set above the mean. dHash: 9x8 grid, bit set where a cell is brighter than its right neighbour. pHash: 32x32 grid, separable orthonormal DCT-II, the 8x8 lowest frequencies compared with the median of the 63 AC coefficients. Distances are Hamming distances; `combined` adds all three. |
| `internal/group` | BK-tree for radius queries, single-linkage clustering with union-find, and the keep score. |
| `internal/index` | Walks a directory (no symlinks, no hidden folders), hashes files in parallel, reuses entries whose size and modification time did not change, and saves the index atomically. Loading validates that every path stays inside the root. |
| `internal/analysis` | Turns an index into groups, keep suggestions, statistics, nearest-neighbour distances and the edges of the star map. |
| `internal/report` | Table, JSON and Markdown output for `index`, `groups` and `compare`. |
| `internal/synth` | Procedural scenes (gradients, rings, ridges, mosaics, plasma, skylines) and their variants: half-size JPEG, quality-25 JPEG, 3% crop, GIF, quarter-size JPEG. Used by tests and by `serve -demo`. |
| `internal/server` | HTTP server with token guard, JSON API, server-side thumbnails with a bounded cache, regrouping without rehashing, a directory watcher and server-sent events. |

## Hashing pipeline

1. Decode the header and refuse images above the pixel budget.
2. Average every source pixel into a 64x64 luminance grid (Rec. 601 weights,
   the same JPEG uses, so a PNG and its JPEG copy agree).
3. Derive the 8x8, 9x8 and 32x32 grids from the 64x64 grid.
4. Compute the three hashes and store them as 16 hex digits each.

## Grouping

Every image is inserted into a BK-tree; before insertion it is queried for
all images within the threshold, and each hit is joined in a union-find.
The result is single linkage: an original, its resized copy and a
recompressed copy of the resized copy end up together even if the first and
last are further apart than the threshold.

## Keep score

```
score = 60 * pixels / max pixels in group
      + 25 * format (png 1.0, jpeg 0.6, gif 0.2)
      + 15 * bytes / max bytes among copies of the same format and size
```

## Dashboard

The UI is plain HTML, CSS and JavaScript embedded with `go:embed`. The
browser never reads an original image: it asks `/api/thumb?id=N`, and the
server decodes the file and returns a 256-pixel JPEG. State changes (scan
start, progress, scan end, new settings) are pushed as server-sent events;
the page then fetches `/api/state` again.

The star map is a force simulation on a canvas: pairwise repulsion, springs
along similarity edges whose rest length grows with the hash distance,
cohesion towards each group's centre and weak gravity. With
`prefers-reduced-motion` the layout is settled before the first frame.
