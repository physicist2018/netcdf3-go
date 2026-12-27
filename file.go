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

package netcdf3

import (
	"bufio"
	"encoding/binary"
	"fmt"
)

// Dimension represents a NetCDF-3 dimension.
//
// Name must be 1..NC_MAX_NAME bytes (we don't enforce an exact upper
// bound but allow arbitrary length; the on-disk size is the actual
// length padded to 4 bytes).
type Dimension struct {
	Name string
	Len  int
}

// Attribute represents a NetCDF-3 attribute.
//
// Value is a Go value of one of these concrete types, depending on Type:
//
//	Byte/Char:    []int8
//	Short:        []int16
//	Int:          []int32
//	Float:        []float32
//	Double:       []float64
//	string:       []int8 (one-element []int8, treated as C string by
//	               convention; use AttrString to decode as Go string)
type Attribute struct {
	Name  string
	Type  Type
	Value any
}

// AttrString returns the attribute value as a Go string. It only
// succeeds when Type is Char and Value is []int8 of length 1, which
// is the NetCDF convention for text attributes.
func (a *Attribute) AttrString() (string, bool) {
	b, ok := a.Value.([]int8)
	if !ok || a.Type != Char {
		return "", false
	}
	return string(int8sToBytes(b)), true
}

func int8sToBytes(s []int8) []byte {
	out := make([]byte, len(s))
	for i, v := range s {
		out[i] = byte(v)
	}
	return out
}

// Variable represents a NetCDF-3 variable.
//
// Dims lists the dimension names in declaration order; Shape lists
// the corresponding lengths. Dims and Shape have the same length.
//
// _offset is the absolute byte offset of the variable's data block
// within the file. It is private to avoid confusion; use the
// DataOffset() helper for read access.
type Variable struct {
	Name  string
	Type  Type
	Dims  []string
	Shape []int
	Attrs map[string]*Attribute

	_offset int64
}

// DataOffset returns the absolute byte offset of the variable's data.
func (v *Variable) DataOffset() int64 { return v._offset }

// Size returns the total number of elements in the variable.
func (v *Variable) Size() int {
	n := 1
	for _, s := range v.Shape {
		n *= s
	}
	return n
}

// Bytes returns the total on-disk size of the variable in bytes.
func (v *Variable) Bytes() int { return v.Size() * v.Type.Size() }

// File represents an open NetCDF-3 Classic file.
//
// When opened for reading, the header has been fully parsed and
// dimensions, variables and global attributes are available.
type File struct {
	r      readSeeker
	w      writerAt
	bw     *bufio.Writer // lazy; only used for Write mode
	bo     binary.ByteOrder
	ro     bool
	closed bool

	Dims  map[string]*Dimension
	Vars  map[string]*Variable
	Attrs map[string]*Attribute
	order []string // dimension declaration order, used to resolve dim IDs

	// dataBlocks holds raw data per variable, keyed by variable name.
	// Populated by WriteVarData and consumed by Write.
	dataBlocks map[string][]byte

	// varOffsets holds the absolute file position of each variable's
	// offset placeholder in the header. Populated by writeVarBlock
	// and consumed by writeDataBlock.
	varOffsets map[string]int64

	// dataStart is the absolute offset of the first data block.
	// dataEnd is the absolute offset just past the last data block.
	dataStart int64
	dataEnd   int64
}

// Format returns a human-readable identifier for the on-disk format.
func (f *File) Format() string {
	return "NetCDF-3 Classic"
}

// Dim returns the dimension with the given name, or false.
func (f *File) Dim(name string) (*Dimension, bool) {
	d, ok := f.Dims[name]
	return d, ok
}

// Var returns the variable with the given name, or false.
func (f *File) Var(name string) (*Variable, bool) {
	v, ok := f.Vars[name]
	return v, ok
}

// Attr returns the global attribute with the given name, or false.
func (f *File) Attr(name string) (*Attribute, bool) {
	a, ok := f.Attrs[name]
	return a, ok
}

// String returns a short summary of the file.
func (f *File) String() string {
	return fmt.Sprintf("netcdf3.File{dims=%d vars=%d attrs=%d}", len(f.Dims), len(f.Vars), len(f.Attrs))
}
