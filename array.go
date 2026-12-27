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
	"fmt"
	"io"
	"math"
)

// This file provides type-safe, high-level methods for reading and
// writing variable data as ordinary Go slices. Unlike the lower-level
// WriteVarData / Read APIs, which take raw bytes and require the
// caller to encode them in the file's byte order, these helpers take
// typed slices ([]int8, []int16, []float32, ...) and perform the
// encoding / decoding automatically.
//
// Methods are dispatch-on-any rather than fully generic so that the
// public API stays simple:
//
//	if err := f.WriteVar("temperature", data); err != nil { ... }
//	var out []float32
//	if err := f.ReadVar("temperature", &out); err != nil { ... }
//
// The variable must already be declared via DefVar. WriteVar
// requires the slice length to equal v.Size(). ReadVar accepts a nil
// slice as dst and will allocate it for you, or a pre-sized slice
// that you supply yourself.

// WriteVar encodes and stores the elements of data as the variable
// named name. The variable must already be declared via DefVar, and
// len(data) must equal v.Size() (i.e. the product of v.Shape).
//
// Encoding is performed in the file's byte order (big-endian by
// default), so the caller does not have to pre-encode the bytes.
//
// data must be one of []int8, []int16, []int32, []float32 or
// []float64. The slice element type must match the variable's
// declared NetCDF type:

//	Byte / Char  → []int8
//	Short        → []int16
//	Int          → []int32
//	Float        → []float32
//	Double       → []float64
//
// Passing a slice of the wrong element type returns ErrTypeMismatch.
func (f *File) WriteVar(name string, data any) error {
	if f == nil {
		return ErrClosed
	}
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
	switch d := data.(type) {
	case []int8:
		if v.Type != Byte && v.Type != Char {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got []int8", name, v.Type), nil)
		}
		if len(d) != v.Size() {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(d), v.Size()), nil)
		}
		return f.writeInt8(v, d)
	case []int16:
		if v.Type != Short {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got []int16", name, v.Type), nil)
		}
		if len(d) != v.Size() {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(d), v.Size()), nil)
		}
		return f.writeInt16(v, d)
	case []int32:
		if v.Type != Int {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got []int32", name, v.Type), nil)
		}
		if len(d) != v.Size() {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(d), v.Size()), nil)
		}
		return f.writeInt32(v, d)
	case []float32:
		if v.Type != Float {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got []float32", name, v.Type), nil)
		}
		if len(d) != v.Size() {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(d), v.Size()), nil)
		}
		return f.writeFloat32(v, d)
	case []float64:
		if v.Type != Double {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got []float64", name, v.Type), nil)
		}
		if len(d) != v.Size() {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(d), v.Size()), nil)
		}
		return f.writeFloat64(v, d)
	}
	return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: unsupported slice type %T", name, data), nil)
}

// ReadVar reads the entire variable named name into *dataPtr. If
// *dataPtr is nil the slice is allocated to match v.Size(); otherwise
// *dataPtr must already have the right length.
//
// The variable is resolved by name from f.Vars. If you also need the
// *Variable for other operations, use (*File).Var to look it up
// yourself.
func (f *File) ReadVar(name string, dataPtr any) error {
	return f.readVar(name, dataPtr, 0)
}

// ReadAtVar reads into *dataPtr starting at the given flat element
// index. If *dataPtr is nil a slice of length v.Size()-start is
// allocated; otherwise *dataPtr must have the correct length.
func (f *File) ReadAtVar(name string, dataPtr any, start int) error {
	return f.readVar(name, dataPtr, start)
}

// readVar is the shared workhorse for ReadVar / ReadAtVar. start==0
// reads from the beginning; any positive value begins at that flat
// element index.
func (f *File) readVar(name string, dataPtr any, start int) error {
	if f == nil {
		return ErrClosed
	}
	if f.r == nil {
		return ErrReadOnly
	}
	if f.closed {
		return ErrClosed
	}
	v, ok := f.Vars[name]
	if !ok {
		return wrap(ErrVariable, name, nil)
	}
	total := v.Size()
	if start < 0 || start > total {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: start %d out of [0,%d]", name, start, total), nil)
	}
	want := total - start

	switch ptr := dataPtr.(type) {
	case *[]int8:
		if v.Type != Byte && v.Type != Char {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got *[]int8", name, v.Type), nil)
		}
		if err := ensureLen(ptr, want); err != nil {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
		}
		return f.readInt8Into(v, *ptr, start)
	case *[]int16:
		if v.Type != Short {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got *[]int16", name, v.Type), nil)
		}
		if err := ensureLen(ptr, want); err != nil {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
		}
		return f.readInt16Into(v, *ptr, start)
	case *[]int32:
		if v.Type != Int {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got *[]int32", name, v.Type), nil)
		}
		if err := ensureLen(ptr, want); err != nil {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
		}
		return f.readInt32Into(v, *ptr, start)
	case *[]float32:
		if v.Type != Float {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got *[]float32", name, v.Type), nil)
		}
		if err := ensureLen(ptr, want); err != nil {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
		}
		return f.readFloat32Into(v, *ptr, start)
	case *[]float64:
		if v.Type != Double {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, got *[]float64", name, v.Type), nil)
		}
		if err := ensureLen(ptr, want); err != nil {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
		}
		return f.readFloat64Into(v, *ptr, start)
	}
	return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: unsupported pointer type %T", name, dataPtr), nil)
}

// ensureLen allocates *p if nil, or checks its length against want.
func ensureLen[T any](p *[]T, want int) error {
	if *p == nil {
		*p = make([]T, want)
		return nil
	}
	if len(*p) != want {
		return fmt.Errorf("dst len %d, want %d", len(*p), want)
	}
	return nil
}

// --- typed encoders (write) -------------------------------------

func (f *File) writeInt8(v *Variable, data []int8) error {
	out := make([]byte, len(data))
	for i, b := range data {
		out[i] = byte(b)
	}
	f.dataBlocks[v.Name] = out
	return nil
}

func (f *File) writeInt16(v *Variable, data []int16) error {
	out := make([]byte, 2*len(data))
	for i, x := range data {
		f.bo.PutUint16(out[2*i:2*i+2], uint16(x))
	}
	f.dataBlocks[v.Name] = out
	return nil
}

func (f *File) writeInt32(v *Variable, data []int32) error {
	out := make([]byte, 4*len(data))
	for i, x := range data {
		f.bo.PutUint32(out[4*i:4*i+4], uint32(x))
	}
	f.dataBlocks[v.Name] = out
	return nil
}

func (f *File) writeFloat32(v *Variable, data []float32) error {
	out := make([]byte, 4*len(data))
	for i, x := range data {
		f.bo.PutUint32(out[4*i:4*i+4], math.Float32bits(x))
	}
	f.dataBlocks[v.Name] = out
	return nil
}

func (f *File) writeFloat64(v *Variable, data []float64) error {
	out := make([]byte, 8*len(data))
	for i, x := range data {
		f.bo.PutUint64(out[8*i:8*i+8], math.Float64bits(x))
	}
	f.dataBlocks[v.Name] = out
	return nil
}

// --- typed decoders (read) --------------------------------------

func (f *File) readInt8Into(v *Variable, dst []int8, start int) error {
	buf := make([]byte, len(dst))
	if _, err := f.r.Seek(v._offset+int64(start), io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	if _, err := io.ReadFull(f.r, buf); err != nil {
		return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
	}
	for i, b := range buf {
		dst[i] = int8(b)
	}
	return nil
}

func (f *File) readInt16Into(v *Variable, dst []int16, start int) error {
	buf := make([]byte, 2*len(dst))
	if _, err := f.r.Seek(v._offset+int64(start)*2, io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	if _, err := io.ReadFull(f.r, buf); err != nil {
		return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
	}
	for i := range dst {
		dst[i] = int16(f.bo.Uint16(buf[2*i : 2*i+2]))
	}
	return nil
}

func (f *File) readInt32Into(v *Variable, dst []int32, start int) error {
	buf := make([]byte, 4*len(dst))
	if _, err := f.r.Seek(v._offset+int64(start)*4, io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	if _, err := io.ReadFull(f.r, buf); err != nil {
		return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
	}
	for i := range dst {
		dst[i] = int32(f.bo.Uint32(buf[4*i : 4*i+4]))
	}
	return nil
}

func (f *File) readFloat32Into(v *Variable, dst []float32, start int) error {
	buf := make([]byte, 4*len(dst))
	if _, err := f.r.Seek(v._offset+int64(start)*4, io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	if _, err := io.ReadFull(f.r, buf); err != nil {
		return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
	}
	for i := range dst {
		dst[i] = math.Float32frombits(f.bo.Uint32(buf[4*i : 4*i+4]))
	}
	return nil
}

func (f *File) readFloat64Into(v *Variable, dst []float64, start int) error {
	buf := make([]byte, 8*len(dst))
	if _, err := f.r.Seek(v._offset+int64(start)*8, io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	if _, err := io.ReadFull(f.r, buf); err != nil {
		return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
	}
	for i := range dst {
		dst[i] = math.Float64frombits(f.bo.Uint64(buf[8*i : 8*i+8]))
	}
	return nil
}
