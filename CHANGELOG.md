# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.1] - 2026-12-27

### Changed

- Added machine-readable `// SPDX-License-Identifier: GPL-3.0-or-later`
  header to every Go source file for easier license scanning by
  automated tooling. No functional change.

[1.0.1]: https://github.com/physicist2018/netcdf3-go/releases/tag/v1.0.1

## [1.0.0] - 2026-12-27

### Added

- Initial public release of `netcdf3-go`, a pure-Go reader/writer for
  NetCDF-3 Classic format files.
- Full support for the six Classic data types: `byte`, `char`, `short`,
  `int`, `float`, `double`.
- Global and per-variable typed attributes.
- Scalar (zero-dimensional) variables and arbitrary-rank
  multi-dimensional variables.
- High-level typed helpers for arbitrary-rank arrays:
  `WriteVar` / `ReadVar` / `ReadAtVar`.
- Multi-dimensional slice helpers: `WriteVarN` / `ReadVarN` /
  `ReadAtVarN` (accept `[]T`, `[][]T`, `[][][]T`, ... of any depth).
- Sub-region reads via `ReadSlice` with a `Range` per dimension,
  supporting half-open intervals, strided reads, and negative steps
  (reversed slices).
- Generic, compile-time-checked variants: `WriteVarG` / `ReadVarG` /
  `ReadAtVarG` and `WriteVarNG` / `ReadVarNG` / `ReadAtVarNG`.
- Byte order auto-detection on read; big-endian write by default for
  maximum interop with the reference C library.
- Empty arrays encoded with the NC_UNSPECIFIED (ABSENT) marker
  (`0x00000000`), matching reference implementations.
- Buffered writer for efficient file output.
- Round-trip interop verified against `ncgen` and `ncdump`.

### License

- Released under the **GNU General Public License v3.0 or later**
  (SPDX: `GPL-3.0-or-later`).
  See the [`LICENSE`](./LICENSE) file for the full text.

[1.0.0]: https://github.com/physicist2018/netcdf3-go/releases/tag/v1.0.0
