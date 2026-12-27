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
	"io"
	"math"
	"sort"
)

// DefDim defines a new dimension. Classic format does NOT support
// unlimited dimensions, so size must be >= 0.
func (f *File) DefDim(name string, size int) (*Dimension, error) {
	if f.w == nil {
		return nil, ErrReadOnly
	}
	if f.closed {
		return nil, ErrClosed
	}
	if !isValidName(name) {
		return nil, wrap(ErrInvalidName, name, nil)
	}
	if size < 0 {
		return nil, wrap(ErrDimension, fmt.Sprintf("%q: negative size %d", name, size), nil)
	}
	if _, exists := f.Dims[name]; exists {
		return nil, wrap(ErrDuplicateName, fmt.Sprintf("dimension %q", name), nil)
	}
	d := &Dimension{Name: name, Len: size}
	f.Dims[name] = d
	f.order = append(f.order, name)
	return d, nil
}

// DefVar defines a new variable. dims lists the dimension names in
// the order they should appear in the variable's shape; use an empty
// slice for a scalar variable.
func (f *File) DefVar(name string, t Type, dims []string) (*Variable, error) {
	if f.w == nil {
		return nil, ErrReadOnly
	}
	if f.closed {
		return nil, ErrClosed
	}
	if !isValidName(name) {
		return nil, wrap(ErrInvalidName, name, nil)
	}
	if !validType(t) {
		return nil, wrap(ErrUnsupported, fmt.Sprintf("var %q: type %v", name, t), nil)
	}
	if _, exists := f.Vars[name]; exists {
		return nil, wrap(ErrDuplicateName, fmt.Sprintf("variable %q", name), nil)
	}
	shape := make([]int, len(dims))
	for i, dn := range dims {
		d, ok := f.Dims[dn]
		if !ok {
			return nil, wrap(ErrVariable, fmt.Sprintf("%q: unknown dim %q", name, dn), nil)
		}
		shape[i] = d.Len
	}
	v := &Variable{
		Name:  name,
		Type:  t,
		Dims:  append([]string(nil), dims...),
		Shape: shape,
		Attrs: map[string]*Attribute{},
	}
	f.Vars[name] = v
	return v, nil
}

// PutAttr sets a global attribute.
//
// v must be one of: string, []byte, []int8, []int16, []int32,
// []float32, []float64, int8, int16, int32, float32, float64.
// Scalars are promoted to length-1 arrays.
func (f *File) PutAttr(name string, t Type, v any) error {
	if f.w == nil {
		return ErrReadOnly
	}
	if f.closed {
		return nil
	}
	return f.putAttr(f.Attrs, name, t, v)
}

// PutVarAttr sets an attribute on a variable.
func (f *File) PutVarAttr(varName, name string, t Type, v any) error {
	if f.w == nil {
		return ErrReadOnly
	}
	if f.closed {
		return nil
	}
	vr, ok := f.Vars[varName]
	if !ok {
		return wrap(ErrVariable, varName, nil)
	}
	return f.putAttr(vr.Attrs, name, t, v)
}

func (f *File) putAttr(m map[string]*Attribute, name string, t Type, v any) error {
	if !isValidName(name) {
		return wrap(ErrInvalidName, name, nil)
	}
	if _, exists := m[name]; exists {
		return nil // silent no-op on duplicate, matching the reference
	}
	val, err := normalizeAttrValue(t, v)
	if err != nil {
		return err
	}
	m[name] = &Attribute{Name: name, Type: t, Value: val}
	return nil
}

// normalizeAttrValue converts a Go value into the canonical Go slice
// representation for an attribute of type t.
func normalizeAttrValue(t Type, v any) (any, error) {
	switch t {
	case Byte, Char:
		switch x := v.(type) {
		case string:
			b := []byte(x)
			out := make([]int8, len(b))
			for i, c := range b {
				out[i] = int8(c)
			}
			return out, nil
		case []byte:
			out := make([]int8, len(x))
			for i, c := range x {
				out[i] = int8(c)
			}
			return out, nil
		case []int8:
			return append([]int8(nil), x...), nil
		case int8:
			return []int8{x}, nil
		}
	case Short:
		switch x := v.(type) {
		case []int16:
			return append([]int16(nil), x...), nil
		case int16:
			return []int16{x}, nil
		}
	case Int:
		switch x := v.(type) {
		case []int32:
			return append([]int32(nil), x...), nil
		case int:
			return []int32{int32(x)}, nil
		case int32:
			return []int32{x}, nil
		}
	case Float:
		switch x := v.(type) {
		case []float32:
			return append([]float32(nil), x...), nil
		case float32:
			return []float32{x}, nil
		}
	case Double:
		switch x := v.(type) {
		case []float64:
			return append([]float64(nil), x...), nil
		case float64:
			return []float64{x}, nil
		}
	}
	return nil, wrap(ErrTypeMismatch, fmt.Sprintf("type=%v value=%T", t, v), nil)
}

// WriteVarData supplies the raw bytes for variable v. The slice must
// have length v.Bytes(). The bytes are written verbatim (using the
// file's byte order) at the position chosen by the file layout.
func (f *File) WriteVarData(name string, data []byte) error {
	if f.w == nil {
		return ErrReadOnly
	}
	if f.closed {
		return ErrClosed
	}
	v, ok := f.Vars[name]
	if !ok {
		return wrap(ErrVariable, name, nil)
	}
	if len(data) != v.Bytes() {
		return wrap(ErrShapeMismatch, fmt.Sprintf("%q: got %d bytes, want %d", name, len(data), v.Bytes()), nil)
	}
	f.dataBlocks[name] = append([]byte(nil), data...)
	return nil
}

func isValidName(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, b := range []byte(s) {
		if b < 0x20 || b > 0x7E || b == '/' {
			return false
		}
	}
	return true
}

// Write encodes and writes the entire file header followed by all
// variable data. After Write returns successfully the file is
// consistent and may be read by other NetCDF-3 readers.
func (f *File) Write() error {
	if f.w == nil {
		return ErrReadOnly
	}
	if f.closed {
		return ErrClosed
	}
	if err := f.writeHeader(); err != nil {
		return err
	}
	// Write data blocks in declaration order.
	for _, name := range f.sortedVarNames() {
		v := f.Vars[name]
		if err := f.writeDataBlock(v); err != nil {
			return err
		}
	}
	return f.Flush()
}

func (f *File) sortedVarNames() []string {
	out := make([]string, 0, len(f.Vars))
	for n := range f.Vars {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// writeHeader encodes the header portion of the file using the
// NetCDF-3 Classic layout: three top-level arrays (dim, attr, var),
// each prefixed by (tag, count), with no inter-entry padding.
func (f *File) writeHeader() error {
	w := f.bufioWriter()
	bo := f.bo

	// 1) Dimension array.
	if len(f.order) == 0 {
		if err := writeArrayHeader(w, tagAbsent, 0, bo); err != nil {
			return err
		}
	} else {
		if err := writeArrayHeader(w, tagDim, int32(len(f.order)), bo); err != nil {
			return err
		}
		for _, name := range f.order {
			d := f.Dims[name]
			if err := writeDim(w, d, bo); err != nil {
				return err
			}
		}
	}

	// 2) Global attribute array.
	if err := writeAttrArray(w, f.Attrs, bo); err != nil {
		return err
	}

	// 3) Variable array.
	if len(f.Vars) == 0 {
		if err := writeArrayHeader(w, tagAbsent, 0, bo); err != nil {
			return err
		}
	} else {
		if err := writeArrayHeader(w, tagVar, int32(len(f.Vars)), bo); err != nil {
			return err
		}
		for _, name := range f.sortedVarNames() {
			v := f.Vars[name]
			if err := f.writeVarEntry(w, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeArrayHeader writes the (tag, count) pair that prefixes each
// top-level array in the header.
func writeArrayHeader(w io.Writer, tag, count int32, bo binary.ByteOrder) error {
	var buf [8]byte
	bo.PutUint32(buf[0:4], uint32(tag))
	bo.PutUint32(buf[4:8], uint32(count))
	_, err := w.Write(buf[:])
	return err
}

// writeDim encodes one NC_DIMENSION entry:
//
//	name_len | name + padding | dim_size
func writeDim(w io.Writer, d *Dimension, bo binary.ByteOrder) error {
	nameBytes := []byte(d.Name)
	var nchars [4]byte
	bo.PutUint32(nchars[:], uint32(len(nameBytes)))
	if _, err := w.Write(nchars[:]); err != nil {
		return err
	}
	if _, err := w.Write(nameBytes); err != nil {
		return err
	}
	if err := writePad(w, len(nameBytes)); err != nil {
		return err
	}
	var size [4]byte
	bo.PutUint32(size[:], uint32(d.Len))
	_, err := w.Write(size[:])
	return err
}

// writeAttrArray encodes the (tag, count, attrs...) form used for
// both global attributes and per-variable attributes.
func writeAttrArray(w io.Writer, attrs map[string]*Attribute, bo binary.ByteOrder) error {
	if len(attrs) == 0 {
		return writeArrayHeader(w, tagAbsent, 0, bo)
	}
	list := sortedAttrs(attrs)
	if err := writeArrayHeader(w, tagAttr, int32(len(list)), bo); err != nil {
		return err
	}
	for _, a := range list {
		if err := writeAttrEntry(w, a, bo); err != nil {
			return err
		}
	}
	return nil
}

// writeAttrEntry encodes one NC_ATTRIBUTE entry:
//
//	name_len | name + padding | nc_type | nelems | data + padding
func writeAttrEntry(w io.Writer, a *Attribute, bo binary.ByteOrder) error {
	nameBytes := []byte(a.Name)
	payload, err := encodeAttrPayload(a.Type, a.Value, bo)
	if err != nil {
		return err
	}
	var nchars [4]byte
	bo.PutUint32(nchars[:], uint32(len(nameBytes)))
	if _, err := w.Write(nchars[:]); err != nil {
		return err
	}
	if _, err := w.Write(nameBytes); err != nil {
		return err
	}
	if err := writePad(w, len(nameBytes)); err != nil {
		return err
	}
	var hdr [8]byte
	bo.PutUint32(hdr[0:4], uint32(a.Type))
	bo.PutUint32(hdr[4:8], uint32(payloadLen(a.Type, a.Value)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := w.Write(payload); err != nil {
		return err
	}
	return writePad(w, len(payload))
}

func sortedAttrs(m map[string]*Attribute) []*Attribute {
	out := make([]*Attribute, 0, len(m))
	for _, a := range m {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func writePad(w io.Writer, n int) error {
	pad := pad4(n)
	if pad == 0 {
		return nil
	}
	var buf [3]byte
	_, err := w.Write(buf[:pad])
	return err
}

// roundUp4 returns n rounded up to the nearest multiple of 4.
func roundUp4(n int) int { return (n + 3) &^ 3 }

func payloadLen(t Type, v any) int {
	switch x := v.(type) {
	case []int8:
		return len(x)
	case []int16:
		return len(x)
	case []int32:
		return len(x)
	case []float32:
		return len(x)
	case []float64:
		return len(x)
	}
	return 0
}

// encodeAttrPayload returns the raw payload bytes for an attribute.
func encodeAttrPayload(t Type, v any, bo binary.ByteOrder) ([]byte, error) {
	switch x := v.(type) {
	case []int8:
		out := make([]byte, len(x))
		for i, b := range x {
			out[i] = byte(b)
		}
		return out, nil
	case []int16:
		out := make([]byte, 2*len(x))
		for i, s := range x {
			bo.PutUint16(out[2*i:2*i+2], uint16(s))
		}
		return out, nil
	case []int32:
		out := make([]byte, 4*len(x))
		for i, w := range x {
			bo.PutUint32(out[4*i:4*i+4], uint32(w))
		}
		return out, nil
	case []float32:
		out := make([]byte, 4*len(x))
		for i, f := range x {
			bo.PutUint32(out[4*i:4*i+4], math.Float32bits(f))
		}
		return out, nil
	case []float64:
		out := make([]byte, 8*len(x))
		for i, f := range x {
			bo.PutUint64(out[8*i:8*i+8], math.Float64bits(f))
		}
		return out, nil
	}
	return nil, wrap(ErrTypeMismatch, fmt.Sprintf("encode attr type=%v", t), nil)
}

// writeVarEntry encodes one NC_VARIABLE entry:
//
//	name_len | name + padding | ndims | dimids | (local attr array)
//	| nc_type | vsize | offset (placeholder)
//
// The offset placeholder is patched by writeDataBlock once the data
// position is known.
func (f *File) writeVarEntry(w *bufio.Writer, v *Variable) error {
	nameBytes := []byte(v.Name)
	var nameLen [4]byte
	f.bo.PutUint32(nameLen[:], uint32(len(nameBytes)))
	if _, err := w.Write(nameLen[:]); err != nil {
		return err
	}
	if _, err := w.Write(nameBytes); err != nil {
		return err
	}
	if err := writePad(w, len(nameBytes)); err != nil {
		return err
	}
	var ndimsBuf [4]byte
	f.bo.PutUint32(ndimsBuf[:], uint32(len(v.Dims)))
	if _, err := w.Write(ndimsBuf[:]); err != nil {
		return err
	}
	for _, dn := range v.Dims {
		id := dimIndex(f.order, dn)
		var b [4]byte
		f.bo.PutUint32(b[:], uint32(id))
		if _, err := w.Write(b[:]); err != nil {
			return err
		}
	}
	// Variable's local attribute array (NC_ATTRIBUTE | count | attrs...).
	if err := writeAttrArray(w, v.Attrs, f.bo); err != nil {
		return err
	}
	// nc_type | vsize | offset-placeholder. Record the absolute file
	// position of the offset field so it can be patched after the
	// header is flushed and data starts writing.
	if err := w.Flush(); err != nil {
		return err
	}
	curPos, err := f.underlyingPos()
	if err != nil {
		return err
	}
	f.varOffsets[v.Name] = curPos + 8 // offset is the third uint32 of the tail.

	var tail [12]byte
	f.bo.PutUint32(tail[0:4], uint32(v.Type))
	f.bo.PutUint32(tail[4:8], uint32(v.Bytes())) // vsize
	f.bo.PutUint32(tail[8:12], 0)                // offset placeholder
	_, err = w.Write(tail[:])
	return err
}

func dimIndex(order []string, name string) int {
	for i, n := range order {
		if n == name {
			return i
		}
	}
	return -1
}

// writeDataBlock writes a variable's data and patches its offset in
// the header.
func (f *File) writeDataBlock(v *Variable) error {
	w := f.bufioWriter()
	data, ok := f.dataBlocks[v.Name]
	if !ok {
		return wrap(ErrVariable, fmt.Sprintf("%q: no data supplied", v.Name), nil)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	curPos, err := f.underlyingPos()
	if err != nil {
		return err
	}
	if err := f.patchUint32At(f.varOffsets[v.Name], uint32(curPos)); err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	return writePad(w, len(data))
}

// underlyingPos returns the absolute position of the next byte to be
// written to the underlying writer (after any buffered bytes).
func (f *File) underlyingPos() (int64, error) {
	type seeker interface {
		Seek(offset int64, whence int) (int64, error)
	}
	s, ok := f.w.(seeker)
	if !ok {
		return 0, wrap(ErrSeekRequired, "underlying writer must be an io.WriteSeeker", nil)
	}
	pos, err := s.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	return pos, nil
}

// patchUint32At overwrites a 4-byte uint32 at the given absolute
// position in the file, returning the file to its original position
// afterwards (so the buffered writer state stays consistent).
func (f *File) patchUint32At(absPos int64, value uint32) error {
	type writeSeeker interface {
		io.Writer
		Seek(offset int64, whence int) (int64, error)
	}
	s, ok := f.w.(writeSeeker)
	if !ok {
		return wrap(ErrSeekRequired, "patching offsets requires io.WriteSeeker", nil)
	}
	curPos, err := s.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err := s.Seek(absPos, io.SeekStart); err != nil {
		return err
	}
	var buf [4]byte
	f.bo.PutUint32(buf[:], value)
	if _, err := s.Write(buf[:]); err != nil {
		return err
	}
	if _, err := s.Seek(curPos, io.SeekStart); err != nil {
		return err
	}
	return nil
}
