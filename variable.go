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

// ReadAt reads variable data into dst starting at the given flat
// offset (0-based, in elements). The dst slice length determines how
// many elements are read.
//
// dst must be a pointer to a slice of the appropriate Go type for
// v.Type (see Type documentation). ReadAt does not perform type
// conversion; use ReadAs for that.
func (f *File) ReadAt(v *Variable, dst any, start int) error {
	if f.r == nil {
		return ErrReadOnly
	}
	if f.closed {
		return ErrClosed
	}
	if start < 0 || start >= v.Size() {
		return wrap(ErrShapeMismatch, fmt.Sprintf("start %d out of [0,%d)", start, v.Size()), nil)
	}
	expected := v.Size() - start
	return f.readTyped(v, dst, start, expected)
}

// Read reads the entire variable into dst.
func (f *File) Read(v *Variable, dst any) error {
	return f.ReadAt(v, dst, 0)
}

// readTyped dispatches to the typed reader for v.Type.
func (f *File) readTyped(v *Variable, dst any, start, count int) error {
	if _, err := f.r.Seek(v._offset+int64(start)*int64(v.Type.Size()), io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	switch v.Type {
	case Byte, Char:
		p, ok := dst.(*[]int8)
		if !ok {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: expected *[]int8", v.Name), nil)
		}
		if got := len(*p); got != count {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: dst len %d, want %d", v.Name, got, count), nil)
		}
		buf := make([]byte, count)
		if _, err := io.ReadFull(f.r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			(*p)[i] = int8(buf[i])
		}
		return nil
	case Short:
		p, ok := dst.(*[]int16)
		if !ok {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: expected *[]int16", v.Name), nil)
		}
		if got := len(*p); got != count {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: dst len %d, want %d", v.Name, got, count), nil)
		}
		buf := make([]byte, 2*count)
		if _, err := io.ReadFull(f.r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			(*p)[i] = int16(f.bo.Uint16(buf[2*i : 2*i+2]))
		}
		return nil
	case Int:
		p, ok := dst.(*[]int32)
		if !ok {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: expected *[]int32", v.Name), nil)
		}
		if got := len(*p); got != count {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: dst len %d, want %d", v.Name, got, count), nil)
		}
		buf := make([]byte, 4*count)
		if _, err := io.ReadFull(f.r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			(*p)[i] = int32(f.bo.Uint32(buf[4*i : 4*i+4]))
		}
		return nil
	case Float:
		p, ok := dst.(*[]float32)
		if !ok {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: expected *[]float32", v.Name), nil)
		}
		if got := len(*p); got != count {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: dst len %d, want %d", v.Name, got, count), nil)
		}
		buf := make([]byte, 4*count)
		if _, err := io.ReadFull(f.r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			(*p)[i] = math.Float32frombits(f.bo.Uint32(buf[4*i : 4*i+4]))
		}
		return nil
	case Double:
		p, ok := dst.(*[]float64)
		if !ok {
			return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: expected *[]float64", v.Name), nil)
		}
		if got := len(*p); got != count {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: dst len %d, want %d", v.Name, got, count), nil)
		}
		buf := make([]byte, 8*count)
		if _, err := io.ReadFull(f.r, buf); err != nil {
			return wrap(ErrTruncated, fmt.Sprintf("var %q", v.Name), isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			(*p)[i] = math.Float64frombits(f.bo.Uint64(buf[8*i : 8*i+8]))
		}
		return nil
	}
	return wrap(ErrUnsupported, fmt.Sprintf("var %q: type %v", v.Name, v.Type), nil)
}
