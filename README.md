# netcdf3-go

Pure-Go reader and writer for **NetCDF-3 Classic** files (`CDF\x01`).

[![Go Reference](https://pkg.go.dev/badge/github.com/physicist2018/netcdf3-go.svg)](https://pkg.go.dev/github.com/physicist2018/netcdf3-go)
[![Documentation](https://img.shields.io/badge/docs-physicist2018.github.io%2Fnetcdf3--go-blue)](https://physicist2018.github.io/netcdf3-go/)

No cgo, no external dependencies, no build tags. Cross-compiles
natively to every Go platform. Tested with Go 1.24+.

The package produces files that round-trip cleanly through the
reference C tools (`ncgen`, `ncdump`) and reads files produced by
them. Both 64-bit-offset (CDF-2) and CDF-5 variants are out of scope.

## Features

- Full read/write support for the Classic NetCDF-3 format.
- All six Classic types: `byte`, `char`, `short`, `int`, `float`, `double`.
- Global and per-variable typed attributes.
- Scalar (zero-dimensional) variables.
- Multi-dimensional variables with arbitrary shape.
- High-level `WriteVar` / `ReadVar` typed helpers for arbitrary-rank
  arrays — no manual byte encoding required.
- Generic, compile-time-checked `WriteVarG` / `ReadVarG` variants
  for callers that prefer type-safe APIs.
- Multi-dimensional `WriteVarN` / `ReadVarN` for nested Go slices
  (`[]T`, `[][]T`, `[][][]T`, ...) of any depth.
- Generic `WriteVarNG` / `ReadVarNG` for the same nested-slice API
  with compile-time-checked leaf element type.
- Sub-region reads via `ReadSlice` with `Range` per dimension —
  supports half-open intervals and strided reads.
- Empty arrays encoded with the NC_UNSPECIFIED (ABSENT) marker
  (`0x00000000`), matching reference implementations.
- Byte order auto-detection on read; big-endian write by default for
  maximum interop with the C library.
- Buffered writer for efficient file output.

## Install

```sh
go get github.com/physicist2018/netcdf3-go
```

The package has no third-party dependencies.

## Quick start

### Write a file

```go
package main

import (
    "encoding/binary"
    "log"
    "math"

    netcdf3 "github.com/physicist2018/netcdf3-go"
)

func main() {
    f, err := netcdf3.Create("out.nc")
    if err != nil {
        log.Fatal(err)
    }
    defer f.Close()

    // Dimensions are referenced by name from variables.
    if _, err := f.DefDim("time", 4); err != nil {
        log.Fatal(err)
    }
    if _, err := f.DefDim("level", 3); err != nil {
        log.Fatal(err)
    }

    // Global attribute.
    if err := f.PutAttr("title", netcdf3.Char, "demo"); err != nil {
        log.Fatal(err)
    }

    // Define a variable over the dimensions above.
    v, err := f.DefVar("temperature", netcdf3.Float, []string{"time", "level"})
    if err != nil {
        log.Fatal(err)
    }
    if err := f.PutVarAttr("temperature", "units", netcdf3.Char, "K"); err != nil {
        log.Fatal(err)
    }

    // Provide the raw bytes for the variable. Encode them in the
    // file's byte order (big-endian by default — see "Byte order"
    // below).
    data := make([]float32, v.Size())
    for i := range data {
        data[i] = float32(i) * 0.5
    }
    if err := f.WriteVarData("temperature", float32BytesBE(data)); err != nil {
        log.Fatal(err)
    }

    // Flush the header and data blocks to disk.
    if err := f.Write(); err != nil {
        log.Fatal(err)
    }
}

func float32BytesBE(s []float32) []byte {
    buf := make([]byte, 4*len(s))
    for i, v := range s {
        binary.BigEndian.PutUint32(buf[4*i:4*i+4], math.Float32bits(v))
    }
    return buf
}
```

#### Typed multi-dimensional arrays

For multi-dimensional variables you can skip the manual byte
encoding entirely by using `WriteVar` and `ReadVar`. They take
ordinary Go slices and encode them in the file's byte order for you:

```go
// Write
matrix := []float32{
    1, 2, 3, 4,
    5, 6, 7, 8,
    9, 10, 11, 12,
}
if err := f.WriteVar("temperature", matrix); err != nil {
    log.Fatal(err)
}

// Read (auto-allocates the slice)
var out []float32
if err := f.ReadVar("temperature", &out); err != nil {
    log.Fatal(err)
}
// out == matrix
```

Multi-dimensional data is laid out as a flat row-major slice; for a
variable of shape `[3, 4]` the slice has length 12.

### Read a file

```go
f, err := netcdf3.Open("out.nc")
if err != nil {
    log.Fatal(err)
}
defer f.Close()

// Inspect metadata.
title, ok := f.Attr("title")
if ok {
    if s, ok := title.AttrString(); ok {
        log.Printf("title = %q", s)
    }
}
for name, d := range f.Dims {
    log.Printf("dim %s = %d", name, d.Len)
}
for name, v := range f.Vars {
    log.Printf("var %s : type=%s shape=%v", name, v.Type, v.Shape)
    for an, av := range v.Attrs {
        if s, ok := av.AttrString(); ok {
            log.Printf("  attr %s = %q", an, s)
        } else {
            log.Printf("  attr %s (%s) = %v", an, av.Type, av.Value)
        }
    }
}

// Read variable data into a typed slice that matches v.Type.
v, _ := f.Var("temperature")
data := make([]float32, v.Size())
if err := f.Read(v, &data); err != nil {
    log.Fatal(err)
}
log.Printf("temperature = %v", data)
```

### Verify with the C tools

```sh
ncgen -k1 -o demo.nc demo.cdl
ncdump -h demo.nc           # header only
ncdump -k demo.nc           # format: classic
ncdump demo.nc              # header + data
```

Both `ncgen`-produced and package-produced files are accepted by
`ncdump`, and the package itself reads both flavours.

## API reference

### File lifecycle

```go
func Open(name string) (*File, error)
func Create(name string) (*File, error)
func (*File) Close() error
func (*File) Flush() error
func (*File) Format() string  // always "NetCDF-3 Classic"
func (*File) String() string  // short summary
```

`Open` opens an existing file for reading. `Create` truncates an
existing file or creates a new one for writing. `Close` flushes any
buffered writes and releases the underlying file descriptor.

### Reading

```go
func (*File) Dim(name string) (*Dimension, bool)
func (*File) Var(name string) (*Variable, bool)
func (*File) Attr(name string) (*Attribute, bool)

func (*File) Read(v *Variable, dst any) error
func (*File) ReadAt(v *Variable, dst any, start int) error
```

`dst` must be a pointer to a slice whose element type matches the
variable's `Type`:

| Type    | Slice element |
| ------- | ------------- |
| `Byte`  | `int8`        |
| `Char`  | `int8`        |
| `Short` | `int16`       |
| `Int`   | `int32`       |
| `Float` | `float32`     |
| `Double`| `float64`     |

`Read` loads the whole variable. `ReadAt` starts at the given
flat element index and reads `len(dst)` elements. The byte order is
detected from the file header, so the caller does not have to worry
about it.

### Typed high-level helpers

For multi-dimensional variables the low-level `Read` / `WriteVarData`
API forces the caller to encode and decode raw bytes by hand. The
typed helpers do that for you:

```go
// Write
data := []float32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
if err := f.WriteVar("temperature", data); err != nil { ... }

// Read (auto-allocates)
var out []float32
if err := f.ReadVar("temperature", &out); err != nil { ... }

// Read into a pre-allocated slice
buf := make([]float32, v.Size())
if err := f.ReadVar("temperature", &buf); err != nil { ... }

// Partial read
var tail []float32
if err := f.ReadAtVar("temperature", &tail, 8); err != nil { ... }
```

```go
func (*File) WriteVar(name string, data any) error
func (*File) ReadVar(name string, dataPtr any) error
func (*File) ReadAtVar(name string, dataPtr any, start int) error

// Generic, compile-time-checked variants. T must be one of int8,
// int16, int32, float32 or float64; the type parameter is inferred
// from the slice argument.
func (*File) WriteVarG[T](name string, data []T) error
func (*File) ReadVarG[T](name string, dataPtr *[]T) error
func (*File) ReadAtVarG[T](name string, dataPtr *[]T, start int) error
```

The element type of `data` (on write) or `*dataPtr` (on read) must
match the variable's declared NetCDF type:

| NetCDF type | Go slice element |
| ----------- | ---------------- |
| `Byte`/`Char` | `int8`         |
| `Short`       | `int16`        |
| `Int`         | `int32`        |
| `Float`       | `float32`      |
| `Double`      | `float64`      |

Encoding is performed in the file's byte order, so the caller does
not have to know whether the file is LE or BE. `ReadVar` accepts a
nil slice pointer and allocates it for you; passing a pre-sized
slice is also fine (its length must match the expected element
count).

Variables of arbitrary rank are stored and read as flat
row-major slices. For a `Float` variable with shape `[3, 4]` the
slice has length 12 and the layout is `[r0c0, r0c1, ..., r2c3]`,
matching the C reference library.

### Generic, compile-time-checked variants

`WriteVarG`, `ReadVarG` and `ReadAtVarG` are generic equivalents of
the helpers above. They have identical semantics but the type
parameter is inferred from the slice argument, so passing a slice of
the wrong element type is a compile-time error rather than a runtime
`ErrTypeMismatch`:

```go
// Write — T is inferred as float32.
if err := f.WriteVarG("temperature", data); err != nil { ... }

// Read — T is inferred from *out.
var out []float32
if err := f.ReadVarG("temperature", &out); err != nil { ... }

// Partial read.
if err := f.ReadAtVarG("temperature", &out, 8); err != nil { ... }
```

The supported element types are `int8`, `int16`, `int32`, `float32`
and `float64`. `WriteVar` / `ReadVar` are still the canonical API;
the `*G` variants exist for callers that prefer compile-time type
safety.

### Multi-dimensional Go slices

If you prefer to work with proper nested slices, use `WriteVarN`,
`ReadVarN` and `ReadAtVarN`. They accept `[]T`, `[][]T`,
`[][][]T`, ... of arbitrary depth and handle the row-major
flattening automatically.

```go
// 3x4 matrix of float32 as [][]float32.
matrix := [][]float32{
    {1, 2, 3, 4},
    {5, 6, 7, 8},
    {9, 10, 11, 12},
}
if err := f.WriteVarN("temperature", matrix); err != nil {
    log.Fatal(err)
}

// 3D temperature cube: shape [2, 3, 4] = 24 elements.
cube := [][][]float32{
    {
        {1, 2, 3, 4},
        {5, 6, 7, 8},
        {9, 10, 11, 12},
    },
    {
        {13, 14, 15, 16},
        {17, 18, 19, 20},
        {21, 22, 23, 24},
    },
}
if err := f.WriteVarN("temp", cube); err != nil {
    log.Fatal(err)
}

// Read back into the right nested structure.
var out [][][]float32
if err := f.ReadVarN("temp", &out); err != nil {
    log.Fatal(err)
}
// out has shape [2][3][4] and matches cube.
```

The `*NG` variants are the compile-time-checked equivalents. Because
Go cannot infer the leaf element type from an `any` argument, you
must specify it explicitly:

```go
// T is supplied as a type argument (float32 here).
if err := f.WriteVarNG[float32]("temp", cube); err != nil {
    log.Fatal(err)
}

var out [][][]float32
if err := f.ReadVarNG[float32]("temp", &out); err != nil {
    log.Fatal(err)
}
```

```go
func (*File) WriteVarN(name string, data any) error
func (*File) ReadVarN(name string, dataPtr any) error
func (*File) ReadAtVarN(name string, dataPtr any, start int) error

// Generic, compile-time-checked variants. T must be one of int8,
// int16, int32, float32 or float64; the type parameter is supplied
// explicitly because Go cannot infer it from an `any` argument
// (the slice nesting depth is variable):
func (*File) WriteVarNG[T](name string, data any) error
func (*File) ReadVarNG[T](name string, dataPtr any) error
func (*File) ReadAtVarNG[T](name string, dataPtr any, start int) error
```

The leaf element type must be `int8`, `int16`, `int32`, `float32`
or `float64` and must match the variable's NetCDF type. The total
element count (across all inner slices) must equal `v.Size()`. The
shape of the slice must match the variable's declared shape:

- Outer length = first dimension
- Each inner slice length = next dimension
- And so on, recursively

For a scalar (zero-dimensional) variable use the flat `WriteVar`
/ `ReadVar` API with a single-element slice — there are no
dimensions to nest against.

### Sub-regions: reading slices of a variable

To read only part of a variable, use `ReadSlice` with a list of
`Range` values — one per dimension. Each `Range` describes a
half-open `[Start, Stop)` interval with an optional `Step`. Python /
NumPy conventions are used:

```go
// A is a [NPOINTS, NROWS] variable. Read A[1:5, 2:7] into a 4x5 matrix.
var dst [][]float32
if err := f.ReadSlice("A", []netcdf3.Range{
    {Start: 1, Stop: 5},
    {Start: 2, Stop: 7},
}, &dst); err != nil { ... }
```

```go
func (*File) ReadSlice(name string, ranges []Range, dstPtr any) error
```

Range semantics:

| Range                       | Meaning                                  |
| --------------------------- | ---------------------------------------- |
| `Range{}`                   | Full axis, step 1                        |
| `{Start: 1, Stop: 5}`       | `[1, 5)` (4 elements)                    |
| `{Start: 0, Stop: 10, Step: 2}` | Every other element (5 elements)      |
| `{Step: 2}`                 | Full axis with step 2                    |
| `{Start: 9, Stop: -1, Step: -1}` | Reversed slice (10 elements)         |

- Missing trailing ranges are read in full.
- `dstPtr` may be a nil slice (the full nested structure is
  allocated) or a pre-sized slice matching the sub-region shape.
- Strided reads (Step != 1) are slower because each element is
  read individually, since the file is stored row-major and a
  stride breaks the contiguous run.

### Writing

```go
func (*File) DefDim(name string, size int) (*Dimension, error)
func (*File) DefVar(name string, t Type, dims []string) (*Variable, error)

func (*File) PutAttr(name, value) error
// expanded:
func (*File) PutAttr(name string, t Type, value any) error
func (*File) PutVarAttr(varName, name string, t Type, value any) error

func (*File) WriteVarData(name string, data []byte) error
func (*File) Write() error
```

Workflow:

1. Call `DefDim` for each dimension, in declaration order.
2. Call `PutAttr` for each global attribute.
3. Call `DefVar` for each variable, passing the dimension names
   that shape it. For a scalar variable, pass `nil`.
4. Call `PutVarAttr` for any per-variable attributes.
5. Call `WriteVarData` once per variable to supply its raw bytes.
   `len(data)` must equal `v.Bytes()`.
6. Call `Write` to flush the header and all data blocks to disk.

`Write` is idempotent on its side effects: the file is rewritten in
full each time. Variable data blocks are written in sorted
(declaration-stable) order.

### Attribute value types

`PutAttr` / `PutVarAttr` accept these Go types and promote scalars
to length-1 arrays automatically:

| `Type`    | Accepted Go types                                  |
| --------- | -------------------------------------------------- |
| `Byte`    | `[]byte`, `[]int8`, `string`, `int8`               |
| `Char`    | `[]byte`, `[]int8`, `string`, `int8`               |
| `Short`   | `[]int16`, `int16`                                 |
| `Int`     | `[]int32`, `int32`, `int`                          |
| `Float`   | `[]float32`, `float32`                             |
| `Double`  | `[]float64`, `float64`                             |

The on-disk representation stores the raw bytes after encoding; use
`AttrString` on a `Char` attribute (a `[]int8` of length 1) to
decode it as a Go `string`.

### Variable accessors

```go
func (*Variable) Size() int          // total element count
func (*Variable) Bytes() int         // total bytes on disk
func (*Variable) DataOffset() int64  // absolute file offset of the data block
```

`Shape` and `Dims` are exported slices available on the
`*Variable` returned by `f.Var(...)`. `Dims` lists the dimension
names, `Shape` lists the corresponding lengths.

### Sentinel errors

```go
var (
    ErrBadMagic      // wrong magic bytes
    ErrUnknownFormat // byte order not recognised
    ErrTruncated     // unexpected EOF
    ErrBadTag        // invalid tag in header
    ErrUnsupported   // unsupported feature
    ErrDimension     // dimension error
    ErrVariable      // variable error
    ErrAttribute     // attribute error
    ErrClosed        // file is closed
    ErrReadOnly      // file is read-only
    ErrSeekRequired  // reader is not an io.Seeker
    ErrShapeMismatch // shape mismatch
    ErrTypeMismatch  // type mismatch
    ErrDuplicateName // duplicate name
    ErrNotFound      // not found
    ErrInvalidName   // invalid name
)
```

Use `errors.Is` to test for a specific sentinel.

## Byte order

Per the NetCDF-3 Classic spec, the header is always encoded in XDR
(big-endian). The data section's byte order is normally native, but
in practice the reference C library (`ncgen`) writes the entire file
in big-endian on every platform, and `ncdump` accepts either.

This package follows that convention:

- The **writer** encodes the entire file in big-endian by default,
  producing output that `ncdump` accepts without surprises.
- The **reader** auto-detects the byte order by inspecting the
  three top-level array headers (dim, attr, var) and accepts both
  LE and BE files.

When you supply pre-encoded variable data via `WriteVarData`, encode
it in the file's byte order — which is big-endian by default:

```go
buf := make([]byte, 8)
binary.BigEndian.PutUint64(buf, math.Float64bits(3.14))
f.WriteVarData("x", buf)
```

The test helpers and the example in `examples/basic/main.go` use
`encoding/binary.BigEndian`.

## Limitations

- Streaming format (`SYNC`/`DATA` tags) is **not** supported.
- Unlimited dimensions are **not** supported (Classic format limitation).
- File size is limited to 2 GiB (Classic format limitation).
- The writer rewrites the entire file on each `Write` call; it does
  not implement in-place edits.

## Layout

A Classic NetCDF-3 file looks like this on disk:

```
magic:           "CDF\x01"                          (4 bytes)
numrecs:         0                                  (4 bytes)
dim_array:       NC_DIMENSION(4) | count(4) | dims...
att_array:       NC_ATTRIBUTE(4) | count(4) | attrs...   (global)
var_array:       NC_VARIABLE(4)  | count(4) | vars...
data blocks:     raw, one per variable, in declaration order
```

- All multi-byte numeric fields in the header are big-endian.
- Names are stored as `name_len(4) | name bytes | 0-pad to 4-byte boundary`.
- A variable entry: `name_len | name + pad | ndims | dimids | (local attr array) | nc_type | vsize | offset`.
- Empty arrays (no dims, no global attrs, no vars, or no per-variable
  attrs) are written as the 8-byte pair `NC_UNSPECIFIED=0 | count=0`.
- Each variable's data block is padded to a 4-byte boundary.

## Running the tests

```sh
go test ./...
```

Two integration tests are skipped if the corresponding C tool is not
on `PATH`:

- `TestNcgenInterop` — generates a file with `ncgen` and reads it
  back through the package.
- `TestNcDumpInterop` — writes a file with the package and runs
  `ncdump -h` / `ncdump -k` against it.

## Cross-compilation

The package is pure Go and has no cgo dependencies, so it builds
natively for every supported target:

```sh
GOOS=linux   GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go build ./...
GOOS=darwin  GOARCH=arm64 go build ./...
GOOS=linux   GOARCH=386   go build ./...
```

## Documentation

The rendered API reference is published on every release tag and is
available at:

> <https://physicist2018.github.io/netcdf3-go/>

It is generated from the source godoc comments by the
[`.github/workflows/docs.yml`](./.github/workflows/docs.yml) workflow
using [`gomarkdoc`](https://github.com/princjef/gomarkdoc) and deployed
to the `gh-pages` branch via
[`peaceiris/actions-gh-pages`](https://github.com/peaceiris/actions-gh-pages).

### Why isn't this on pkg.go.dev?

The official [pkg.go.dev](https://pkg.go.dev/github.com/physicist2018/netcdf3-go)
page is reachable but the **API documentation is intentionally not
displayed**. The Go team has a standing
[license policy](https://github.com/golang/pkgsite#license-policy) that
blocks web documentation for packages under copyleft licenses that the
Go team considers incompatible with the permissive licensing of the
`pkg.go.dev` code itself — which includes the GPL-3.0 family
(GPL-3.0, GPL-3.0-or-later, AGPL-3.0, etc.).

This is a Go-team policy, not a problem with the package. `go get`,
`go install`, `go mod`, and `go doc` all work normally:

```sh
# Local documentation, always available:
go doc -all github.com/physicist2018/netcdf3-go

# Or browse source comments on GitHub:
# https://github.com/physicist2018/netcdf3-go/tree/main
```

## License

netcdf3-go is free software: you can redistribute it and/or modify it
under the terms of the **GNU General Public License v3.0 or later**
(SPDX: [`GPL-3.0-or-later`](https://spdx.org/licenses/GPL-3.0-or-later.html))
as published by the Free Software Foundation.

Copyright (C) 2024-2026 Константин Шмирко <kshmirko@dvo.ru>

See the full text in the [`LICENSE`](./LICENSE) file, or visit
<https://www.gnu.org/licenses/gpl-3.0.html>.
