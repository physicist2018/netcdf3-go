// SPDX-License-Identifier: GPL-3.0-or-later
//
// Copyright (C) 2024-2026 Константин Шмирко <kshmirko@dvo.ru>
//
// This file is part of the netcdf3-go package.
//
// netcdf3-go is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// netcdf3-go is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>.

// Package netcdf3 provides pure-Go read/write access to NetCDF-3
// Classic format files. No cgo, no third-party dependencies.
//
// The Classic format uses 32-bit offsets and supports these data types:
// byte, char, short, int, float, double.
//
// A file has the following on-disk layout:
//
//	magic:           "CDF\x01"            (4 bytes)
//	numrecs:         int32                (4 bytes) — must be 0; record vars unsupported
//	dim_array:       NC_DIMENSION(4) | count(4) | dims...
//	att_array:       NC_ATTRIBUTE(4) | count(4) | attrs...   (global attributes)
//	var_array:       NC_VARIABLE(4)  | count(4) | vars...
//	data blocks:     raw, one per variable, in declaration order
//
// A dimension entry contains:
//
//	name_len (int32) | name + padding (roundUp4(name_len)) | size (int32)
//
// An attribute entry contains:
//
//	name_len (int32) | name + padding | nc_type (int32) | nelems (int32) | data + padding
//
// A variable entry contains:
//
//	name_len (int32) | name + padding | ndims (int32) | dimids (ndims * int32)
//	| att_array (NC_ATTRIBUTE | count | attrs...)
//	| nc_type (int32) | vsize (int32) | offset (int32)
//
// Empty dim/attr/var arrays (and empty per-variable attr arrays) are encoded
// with the special "ABSENT" tag 0x00000000 (NC_UNSPECIFIED) and count 0.
package netcdf3

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// Mode selects how a file is opened.
type Mode int

const (
	// ReadOnly opens an existing file for reading. The file must
	// be a NetCDF-3 Classic file.
	ReadOnly Mode = iota
	// Write truncates an existing file or creates a new one for
	// writing. Use the DefDim / DefVar / Write API to populate it.
	Write
)

// readSeeker is the subset of *os.File used by the reader. We accept
// any io.ReadSeekCloser so callers can pass section readers.
type readSeeker interface {
	io.Reader
	io.Seeker
	io.Closer
}

// writerAt is the subset of *os.File used by the writer.
type writerAt interface {
	io.Writer
	io.Closer
}

// Open opens the named NetCDF-3 Classic file for reading.
func Open(name string) (*File, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	return openReader(f)
}

// openReader wraps an existing io.ReadSeeker as a File.
func openReader(rs readSeeker) (*File, error) {
	if err := readMagic(rs); err != nil {
		_ = rs.Close()
		return nil, err
	}
	// Skip the 4-byte numrecs field. Classic files always have it
	// zero, but we don't need to inspect it — the byte-order detector
	// peeks at the dim-array tag that follows.
	if _, err := rs.Seek(4, io.SeekCurrent); err != nil {
		_ = rs.Close()
		return nil, wrap(ErrSeekRequired, "skip numrecs", err)
	}
	// Detect byte order by peeking at the dim-array tag (the first
	// 4 bytes after numrecs). The tag is NC_DIMENSION (0x0A),
	// NC_VARIABLE (0x0B), NC_ATTRIBUTE (0x0C), or NC_UNSPECIFIED (0).
	bo, err := detectByteOrder(rs)
	if err != nil {
		_ = rs.Close()
		return nil, err
	}
	dims, vars, gattrs, err := readHeader(rs, bo)
	if err != nil {
		_ = rs.Close()
		return nil, err
	}
	dimMap := map[string]*Dimension{}
	order := make([]string, 0, len(dims))
	for _, d := range dims {
		dimMap[d.Name] = d
		order = append(order, d.Name)
	}
	varMap := map[string]*Variable{}
	for _, v := range vars {
		varMap[v.Name] = v
	}
	// Compute data layout.
	cur, err := rs.Seek(0, io.SeekCurrent)
	if err != nil {
		_ = rs.Close()
		return nil, wrap(ErrSeekRequired, "", err)
	}
	dataStart := cur
	dataEnd := cur
	for _, v := range vars {
		if v._offset < dataStart {
			_ = rs.Close()
			return nil, wrap(ErrVariable, fmt.Sprintf("%q: offset %d before data start %d", v.Name, v._offset, dataStart), nil)
		}
		end := v._offset + int64(v.Bytes())
		if end > dataEnd {
			dataEnd = end
		}
	}
	// Verify each variable starts at its declared offset by seeking.
	for _, v := range vars {
		if _, err := rs.Seek(v._offset, io.SeekStart); err != nil {
			_ = rs.Close()
			return nil, wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
		}
	}
	if _, err := rs.Seek(0, io.SeekEnd); err != nil {
		_ = rs.Close()
		return nil, wrap(ErrSeekRequired, "", err)
	}

	return &File{
		r:         rs,
		bo:        bo,
		ro:        true,
		Dims:      dimMap,
		Vars:      varMap,
		Attrs:     gattrs,
		order:     order,
		dataStart: dataStart,
		dataEnd:   dataEnd,
	}, nil
}

// Create opens (or creates) the named file for writing as NetCDF-3
// Classic. The file is truncated if it exists.
func Create(name string) (*File, error) {
	f, err := os.Create(name)
	if err != nil {
		return nil, err
	}
	return openWriter(f)
}

// openWriter wraps an existing file-like object for writing.
func openWriter(w writerAt) (*File, error) {
	if _, err := w.Write(magicBytes[:]); err != nil {
		return nil, err
	}
	// numrecs (Classic files always write 0; the "unlimited" semantics
	// are not supported in Classic).
	var numrecsBuf [4]byte
	if _, err := w.Write(numrecsBuf[:]); err != nil {
		return nil, err
	}
	// Classic NetCDF-3 files always encode the header in XDR (big-endian),
	// and matching reference tools such as ncgen also write variable data
	// in big-endian by default. Use big-endian for the whole file so that
	// ncdump and other C-based readers interoperate with our output.
	return &File{
		w:          w,
		bo:         binary.BigEndian,
		Dims:       map[string]*Dimension{},
		Vars:       map[string]*Variable{},
		Attrs:      map[string]*Attribute{},
		order:      []string{},
		dataBlocks: map[string][]byte{},
		varOffsets: map[string]int64{},
	}, nil
}

// Close releases resources associated with the file. Reading a closed
// file returns ErrClosed.
func (f *File) Close() error {
	if f.closed {
		return nil
	}
	f.closed = true
	if f.r != nil {
		if err := f.r.Close(); err != nil {
			return err
		}
	}
	if f.w != nil {
		if err := f.Flush(); err != nil {
			return err
		}
		return f.w.Close()
	}
	return nil
}

// Flush flushes any buffered writes to the underlying file. It is
// called automatically by Close but may also be invoked manually.
func (f *File) Flush() error {
	if f.bw == nil {
		return nil
	}
	return f.bw.Flush()
}

// bufioWriter returns a buffered writer wrapping f.w, allocating it
// lazily on first call.
func (f *File) bufioWriter() *bufio.Writer {
	if f.bw == nil {
		f.bw = bufio.NewWriterSize(f.w, 1<<16)
	}
	return f.bw
}
