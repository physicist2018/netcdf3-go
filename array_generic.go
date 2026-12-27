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
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// This file adds a generic, type-safe API alongside the existing
// dispatch-on-any methods in array.go. Both APIs are equivalent in
// functionality; the new one catches type mismatches at compile time
// instead of in a switch statement.
//
// Existing callers of WriteVar / ReadVar / ReadAtVar (which accept
// `any`) are unaffected. New code can opt into compile-time type
// safety via the G-suffix variants:
//
//	if err := f.WriteVarG("temperature", data); err != nil { ... }
//	var out []float32
//	if err := f.ReadVarG("temperature", &out); err != nil { ... }
//
// The type parameter T is inferred from the slice argument, so most
// call sites look identical to the any-based API.

// ncElem is the set of Go element types that map onto NetCDF data
// types. It deliberately excludes Char aliases (NetCDF distinguishes
// byte and char; we accept both via the `Byte` and `Char` constants
// but represent them as the same Go type int8, and the runtime check
// in writeTypedGeneric / readTypedGeneric tolerates either).
type ncElem interface {
	~int8 | ~int16 | ~int32 | ~float32 | ~float64
}

// ncTypeOf returns the NetCDF Type constant corresponding to T.
// It is implemented via a small switch over the type literal because
// Go does not let a generic function map a type parameter to a
// constant directly.
func ncTypeOf[T ncElem]() Type {
	var zero T
	switch any(zero).(type) {
	case int8:
		return Byte
	case int16:
		return Short
	case int32:
		return Int
	case float32:
		return Float
	case float64:
		return Double
	}
	// Unreachable for any T that satisfies ncElem.
	return 0
}

// checkTypeMatch returns nil if ncType matches the declared
// variable type (taking into account that NetCDF Byte and Char share
// the same Go representation).
func checkTypeMatch(declared, ncType Type) bool {
	if declared == ncType {
		return true
	}
	if ncType == Byte && declared == Char {
		return true
	}
	if ncType == Char && declared == Byte {
		return true
	}
	return false
}

// WriteVarG is the type-safe counterpart of WriteVar. The element
// type T must satisfy ncElem (int8, int16, int32, float32, float64)
// and must match the declared NetCDF type of the variable. The slice
// length must equal v.Size().
//
// Unlike WriteVar (which takes `any`), passing a slice of the wrong
// element type is a compile-time error.
func (f *File) WriteVarG[T ncElem](name string, data []T) error {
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
	ncT := ncTypeOf[T]()
	if !checkTypeMatch(v.Type, ncT) {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, slice element type %v", name, v.Type, ncT), nil)
	}
	if len(data) != v.Size() {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(data), v.Size()), nil)
	}
	encodeInto(f.bo, f.dataBlocks, v, ncT, data)
	return nil
}

// ReadVarG is the type-safe counterpart of ReadVar. *dataPtr may be
// a pointer to a nil slice (which will be allocated) or to a
// pre-sized slice (which must have length v.Size()).
func (f *File) ReadVarG[T ncElem](name string, dataPtr *[]T) error {
	return f.readVarG(name, dataPtr, 0)
}

// ReadAtVarG is the type-safe counterpart of ReadAtVar. start is the
// flat element index at which to begin reading.
func (f *File) ReadAtVarG[T ncElem](name string, dataPtr *[]T, start int) error {
	return f.readVarG(name, dataPtr, start)
}

func (f *File) readVarG[T ncElem](name string, dataPtr *[]T, start int) error {
	if f == nil {
		return ErrClosed
	}
	if f.r == nil {
		return ErrReadOnly
	}
	if f.closed {
		return ErrClosed
	}
	if dataPtr == nil {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: nil destination pointer", name), nil)
	}
	v, ok := f.Vars[name]
	if !ok {
		return wrap(ErrVariable, name, nil)
	}
	ncT := ncTypeOf[T]()
	if !checkTypeMatch(v.Type, ncT) {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, slice element type %v", name, v.Type, ncT), nil)
	}
	total := v.Size()
	if start < 0 || start > total {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: start %d out of [0,%d]", name, start, total), nil)
	}
	want := total - start
	if err := ensureLen(dataPtr, want); err != nil {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	return decodeInto(f.bo, f.r, v, ncT, *dataPtr, start)
}

// encodeInto writes src into f.dataBlocks[v.Name] using the file's
// byte order. We use a single switch instead of one branch per ncElem
// to keep the runtime path short.
func encodeInto(bo binary.ByteOrder, blocks map[string][]byte, v *Variable, ncT Type, src any) {
	switch ncT {
	case Byte, Char:
		s := src.([]int8)
		out := make([]byte, len(s))
		for i, b := range s {
			out[i] = byte(b)
		}
		blocks[v.Name] = out
	case Short:
		s := src.([]int16)
		out := make([]byte, 2*len(s))
		for i, x := range s {
			bo.PutUint16(out[2*i:2*i+2], uint16(x))
		}
		blocks[v.Name] = out
	case Int:
		s := src.([]int32)
		out := make([]byte, 4*len(s))
		for i, x := range s {
			bo.PutUint32(out[4*i:4*i+4], uint32(x))
		}
		blocks[v.Name] = out
	case Float:
		s := src.([]float32)
		out := make([]byte, 4*len(s))
		for i, x := range s {
			bo.PutUint32(out[4*i:4*i+4], math.Float32bits(x))
		}
		blocks[v.Name] = out
	case Double:
		s := src.([]float64)
		out := make([]byte, 8*len(s))
		for i, x := range s {
			bo.PutUint64(out[8*i:8*i+8], math.Float64bits(x))
		}
		blocks[v.Name] = out
	}
}

// decodeInto reads into dst starting at flat element index start
// from variable v, using the file's byte order.
func decodeInto(bo binary.ByteOrder, r io.ReadSeeker, v *Variable, ncT Type, dst any, start int) error {
	elemSize := ncT.Size()
	if _, err := r.Seek(v._offset+int64(start)*int64(elemSize), io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	switch ncT {
	case Byte, Char:
		d := dst.([]int8)
		buf := make([]byte, len(d))
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i, b := range buf {
			d[i] = int8(b)
		}
	case Short:
		d := dst.([]int16)
		buf := make([]byte, 2*len(d))
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := range d {
			d[i] = int16(bo.Uint16(buf[2*i : 2*i+2]))
		}
	case Int:
		d := dst.([]int32)
		buf := make([]byte, 4*len(d))
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := range d {
			d[i] = int32(bo.Uint32(buf[4*i : 4*i+4]))
		}
	case Float:
		d := dst.([]float32)
		buf := make([]byte, 4*len(d))
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := range d {
			d[i] = math.Float32frombits(bo.Uint32(buf[4*i : 4*i+4]))
		}
	case Double:
		d := dst.([]float64)
		buf := make([]byte, 8*len(d))
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := range d {
			d[i] = math.Float64frombits(bo.Uint64(buf[8*i : 8*i+8]))
		}
	default:
		return wrap(ErrUnsupported, fmt.Sprintf("var %q: type %v", v.Name, ncT), nil)
	}
	return nil
}
