# Security policy

## Supported versions

Only the latest release receives fixes.

## Reporting a vulnerability

Please open a private security advisory on GitHub
(Security tab, "Report a vulnerability") instead of a public issue. Include
the version, the steps to reproduce and the impact you observed. You will get
a reply within a week.

## Design notes

- pixeltwin is read-only. It never deletes, moves or rewrites an image; the
  only file it writes is the index file you name (and `demo` writes into a
  new, empty directory).
- Image headers are checked against a pixel budget (`-max-pixels`, 100
  megapixels by default) before any pixel data is decoded.
- The directory walk does not follow symbolic links. An index file loaded
  with `-index` is rejected if any entry path is absolute or leaves the root.
- `pixeltwin serve` listens on 127.0.0.1 by default and refuses any other
  address unless `-allow-remote` is given.
- Every API request needs the access token (header `X-Pixeltwin-Token`,
  `Authorization: Bearer`, or the `token` query parameter used by the event
  stream and thumbnails). Tokens are compared in constant time. A random
  128-bit token is created when none is given.
- The browser only receives server-rendered thumbnails, never original files.
- Responses carry `Cache-Control: no-cache`, a restrictive
  Content-Security-Policy and `X-Frame-Options: DENY`.
