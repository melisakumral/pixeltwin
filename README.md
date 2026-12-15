<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="pixeltwin" width="300">
  </picture>
</p>

<p align="center">Find the resized, recompressed and cropped copies of a picture by its visual fingerprint, and keep the best one.</p>

<p align="center">
  <a href="https://github.com/melisakumral/pixeltwin/actions/workflows/ci.yml"><img src="https://github.com/melisakumral/pixeltwin/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/melisakumral/pixeltwin/actions/workflows/codeql.yml"><img src="https://github.com/melisakumral/pixeltwin/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <img src="https://img.shields.io/badge/go-1.25-00ADD8" alt="Go 1.25">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

## What it does

Copies of the same photo pile up on phones and laptops: a smaller export for
the web, a recompressed version that came back from a chat, a lightly cropped
edit, a GIF. The files differ byte for byte, so checksum-based duplicate
finders do not see them.

pixeltwin reads PNG, JPEG and GIF files and computes three 64-bit perceptual
hashes for each one:

- **aHash**: shrink to 8x8 grey cells, set a bit where a cell is brighter than the mean;
- **dHash**: shrink to 9x8, set a bit where a cell is brighter than its right neighbour;
- **pHash**: shrink to 32x32, run a discrete cosine transform (written by hand
  on top of the standard library), keep the 8x8 lowest frequencies and set a
  bit where a coefficient is above the median.

Images whose hashes differ in only a few bits (Hamming distance) look the
same. pixeltwin groups them with a BK-tree and a union-find, then ranks every
group by resolution, format and file size and marks the best copy as
**keep**. It only suggests: it never deletes, moves or rewrites a file.

Results come out as a table, JSON or Markdown, and a local dashboard shows
the library as a star map in which look-alike images pull each other into
constellations.

## Architecture

```mermaid
flowchart LR
    D[(folder)] --> IX[index<br/>walk, decode, hash]
    IX --> PH[phash<br/>aHash, dHash, pHash]
    IX <--> F[(index JSON)]
    IX --> AN[analysis<br/>groups, keep, edges]
    AN --> GR[group<br/>BK-tree, union-find]
    AN --> RE[report<br/>table, json, markdown]
    AN --> SV[server<br/>API, SSE, thumbnails]
    SV --> UI[embedded dashboard]
```

Standard library only (`image`, `image/png`, `image/jpeg`, `image/gif`); the
dashboard is embedded with `go:embed`. See
[docs/architecture.md](docs/architecture.md) for the hashing pipeline, the
grouping and the keep score.

## Screenshots

All screenshots show the procedural demo set: pictures drawn by Go code
(gradients, rings, ridges, mosaics, skylines) and their resized,
recompressed, cropped and GIF copies. No photographs are involved.

| Overview | Star map |
|---|---|
| ![Overview](docs/screenshots/overview.png) | ![Star map](docs/screenshots/starmap.png) |
| **Groups** | **Compare** |
| ![Groups](docs/screenshots/groups.png) | ![Compare](docs/screenshots/compare.png) |
| **Settings** | **About** |
| ![Settings](docs/screenshots/settings.png) | ![About](docs/screenshots/about.png) |

The dashboard also has a light theme:

![Star map, light theme](docs/screenshots/starmap-light.png)

## Install

```sh
go install github.com/melisakumral/pixeltwin/cmd/pixeltwin@latest
```

or download a binary from the [releases](https://github.com/melisakumral/pixeltwin/releases).

## Usage

```
pixeltwin index   [flags] dir          hash every png, jpeg and gif under dir into an index file
pixeltwin groups  [flags] [dir]        list groups of look-alike images and the copy to keep
pixeltwin compare [flags] a b          show the fingerprints of two images and how far apart they are
pixeltwin serve   [flags] dir | -demo  open the star map dashboard on 127.0.0.1
pixeltwin demo    [-o dir]             write the procedural demo image set
```

Try it on the demo set:

```sh
pixeltwin demo -o demo-set
pixeltwin groups demo-set
```

```
GROUP  ACTION     PATH                          SIZE     FORMAT  BYTES      DIST  SCORE
1      keep       camera/neon-skyline.png       640x480  png     6.7 KiB    0     100.0
1      duplicate  edits/neon-skyline_crop.png   602x452  png     6.2 KiB    10    93.1
1      duplicate  phone/neon-skyline_q25.jpg    640x480  jpeg    20.7 KiB   0     90.0
1      duplicate  chat/neon-skyline.gif         640x480  gif     78.1 KiB   0     80.0
1      duplicate  phone/neon-skyline_web.jpg    320x240  jpeg    17.3 KiB   0     45.0
1      duplicate  chat/neon-skyline_tiny.jpg    160x120  jpeg    5.3 KiB    2     33.8
...
41 images, 11 groups, 25 duplicates, 720.0 KiB reclaimable (phash, threshold 12). Nothing was deleted or moved.
```

Index a large library once; later runs only hash new or changed files:

```sh
pixeltwin index -index photos.json -progress ~/Pictures
pixeltwin groups -index photos.json -format markdown > twins.md
pixeltwin groups -index photos.json -hash combined -format json | jq '.groups[].members[] | select(.action=="duplicate") | .path'
```

Compare two files:

```sh
pixeltwin compare camera/tidal-rings.png phone/tidal-rings_q25.jpg
```

```
          A                       B
path      camera/tidal-rings.png  phone/tidal-rings_q25.jpg
size      640x480 png             640x480 jpeg
ahash     0070d8f8f8f8f8d8        0070d8f8f8f8f8d8  distance 0
dhash     4b376b572f6f174b        4b376b572f6f174b  distance 0
phash     402728ef38ef18c7        402728ef38ef18c7  distance 0

verdict: identical phash fingerprints
```

Open the dashboard:

```sh
pixeltwin serve ~/Pictures            # prints http://127.0.0.1:7979/?token=...
pixeltwin serve -demo -token demo     # procedural demo set in a temporary folder
```

The dashboard rescans when files change (`-poll`, 5s by default), streams
progress over server-sent events and can switch the hash and threshold
without hashing again.

### Flags

| Flag | Commands | Default | Meaning |
|---|---|---|---|
| `-hash` | groups, compare, serve | `phash` | `phash`, `dhash`, `ahash` or `combined` (sum of the three, 0-192) |
| `-threshold` | groups, compare, serve | per hash | largest distance still counted as a twin: phash 12, dhash 12, ahash 8, combined 40 |
| `-min-size` | groups | `2` | smallest group to report |
| `-format` | index, groups, compare | `table` | `table`, `json` or `markdown` |
| `-index` | index, groups, serve | | index file; used as a cache when a directory is also given |
| `-workers` | index, groups, serve | CPUs | parallel decoders |
| `-max-pixels` | all | 100000000 | skip images larger than this |
| `-addr` | serve | `127.0.0.1:7979` | listen address |
| `-token` | serve | random | access token, or `$PIXELTWIN_TOKEN` |
| `-allow-remote` | serve | off | allow a non-loopback listen address |

The default thresholds were measured on the demo set: every resized,
recompressed, palette-reduced and 3% cropped copy stays within 10 bits of
its original under pHash, while different pictures are at least 22 bits apart.

### Container

```sh
PIXELTWIN_TOKEN=change-me docker compose -f deploy/docker-compose.yml up --build
# open http://127.0.0.1:7979/?token=change-me
```

## Security note

pixeltwin is read-only: it never deletes, moves or rewrites an image. The
dashboard binds to 127.0.0.1 and refuses other addresses unless
`-allow-remote` is given; every API call needs the access token, compared in
constant time. The browser only receives thumbnails rendered by the server.
Image headers are checked against a pixel budget before decoding, the
directory walk does not follow symbolic links, and index files whose paths
leave the root are rejected. See [SECURITY.md](SECURITY.md).

## License

MIT, Copyright (c) 2026 Melisa. See [LICENSE](LICENSE).
