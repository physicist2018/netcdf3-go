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
	"reflect"
)

// This file adds support for reading sub-regions of multi-dimensional
// variables. Where the previous helpers always read the entire
// variable into a fresh nested slice, ReadSlice takes a list of
// per-dimension ranges and reads only the requested elements.
//
// Usage:
//
//	// Read A[1:5, 2:7] from a [NPOINTS, NROWS] variable.
//	var dst [][]float32
//	if err := f.ReadSlice("A", []netcdf3.Range{
//	    {Start: 1, Stop: 5},
//	    {Start: 2, Stop: 7},
//	}, &dst); err != nil { ... }
//
//	// Read every other element along the first axis.
//	var s []float32
//	if err := f.ReadSlice("A", []netcdf3.Range{
//	    {Step: 2}, // full extent on axis 0, step 2
//	}, &s); err != nil { ... }
//
// Range semantics follow Python / NumPy conventions:
//
//	Start == 0 && Stop == 0 && Step <= 1  → full extent on this axis
//	Start > 0  && Stop > 0                → half-open [Start, Stop)
//	Step > 1                              → strided read
//	A negative Step                       → reversed slice
//
// Contiguous slices (Step == 1) use the fast path; strided reads
// go element-by-element because the file is row-major and a stride
// > 1 breaks the contiguous run.

// Range describes a sub-range along a single dimension. The zero
// value (Start=0, Stop=0, Step=0) is treated as "the full axis with
// step 1".
//
// Examples:
//
//	Range{}                              // full axis, step 1
//	Range{Start: 1, Stop: 5}             // [1, 5)
//	Range{Start: 0, Stop: 10, Step: 2}   // every other element
//	Range{Start: 9, Stop: -1, Step: -1}  // reversed [0, 9]
type Range struct {
	Start int
	Stop  int
	Step  int
}

// resolvedRange is the concrete iteration plan after defaults and
// validation.
type resolvedRange struct {
	start, stop, step, count int
}

// resolve fills in defaults and validates the range against dimLen.
//
// Conventions (Python-like):
//   - Start < 0  → interpret as relative to dimLen (e.g. -1 → dimLen-1)
//   - Stop  < 0  → interpret as relative to dimLen (e.g. -1 → dimLen-1,
//     which is "the last index" for positive step and
//     "before the first index" for negative step)
//   - Start == 0 && Stop == 0  → full axis
//   - Step  < 0 → reversed slice
func (r Range) resolve(dimLen int) (resolvedRange, error) {
	step := r.Step
	if step == 0 {
		step = 1
	}
	start := r.Start
	stop := r.Stop

	switch {
	case start == 0 && stop == 0:
		// Full axis.
		if step > 0 {
			start = 0
			stop = dimLen
		} else {
			start = dimLen - 1
			stop = -1 // "before index 0"
		}
	case step > 0:
		if start < 0 {
			start += dimLen
		}
		if stop < 0 {
			stop += dimLen
		}
		if start < 0 || start > dimLen {
			return resolvedRange{}, fmt.Errorf("start %d out of [0,%d]", r.Start, dimLen)
		}
		if stop < start {
			stop = start
		}
		if stop > dimLen {
			stop = dimLen
		}
	default:
		// Negative step.
		if start < 0 {
			start += dimLen
		}
		// stop == -1 keeps its meaning: "before index 0".
		if stop >= 0 && stop < -1 {
			return resolvedRange{}, fmt.Errorf("stop %d invalid for negative step", r.Stop)
		}
		if start >= dimLen {
			start = dimLen - 1
		}
	}

	count := sliceCount(start, stop, step)
	return resolvedRange{start: start, stop: stop, step: step, count: count}, nil
}

// sliceCount returns the number of elements produced by
// Python-style range(start, stop, step).
func sliceCount(start, stop, step int) int {
	if step > 0 {
		if stop <= start {
			return 0
		}
		return (stop - start + step - 1) / step
	}
	if step < 0 {
		if start <= stop {
			return 0
		}
		return (start - stop + (-step) - 1) / (-step)
	}
	return 0
}

// ReadSlice reads a sub-region of a variable into *dstPtr.
//
// name is the variable name. ranges has one entry per dimension of
// the variable; if fewer entries are supplied the missing trailing
// dimensions are read in full. *dstPtr must be a pointer to a slice
// of the appropriate leaf element type and rank matching the
// sub-region shape (the count along each axis). Pass a nil slice
// to have ReadSlice allocate it.
//
// Examples:
//
//	// Read a 4x5 sub-region of an NxM variable into dst [][]float32.
//	var dst [][]float32
//	f.ReadSlice("A", []netcdf3.Range{
//	    {Start: 1, Stop: 5},
//	    {Start: 2, Stop: 7},
//	}, &dst)
//
//	// Read every 2nd element along axis 0, full axis 1.
//	var s [][]float32
//	f.ReadSlice("A", []netcdf3.Range{{Step: 2}}, &s)
func (f *File) ReadSlice(name string, ranges []Range, dstPtr any) error {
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
	if len(ranges) > len(v.Shape) {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %d ranges, var has %d dims", name, len(ranges), len(v.Shape)), nil)
	}
	// Resolve ranges, padding with full-axis entries.
	resolved := make([]resolvedRange, len(v.Shape))
	for i, dim := range v.Shape {
		r := Range{}
		if i < len(ranges) {
			r = ranges[i]
		}
		rr, err := r.resolve(dim)
		if err != nil {
			return wrap(ErrShapeMismatch, fmt.Sprintf("var %q dim %d: %v", name, i, err), nil)
		}
		resolved[i] = rr
	}
	// Determine leaf element type.
	wantLeaf := ncToGoLeaf(v.Type)
	if wantLeaf == nil {
		return wrap(ErrUnsupported, fmt.Sprintf("var %q: type %v", name, v.Type), nil)
	}
	// Validate dst type and allocate.
	if dstPtr == nil {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: nil destination", name), nil)
	}
	ptrVal := reflect.ValueOf(dstPtr)
	if !ptrVal.IsValid() || ptrVal.Kind() != reflect.Ptr || ptrVal.IsNil() {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: destination must be a non-nil pointer", name), nil)
	}
	dst := ptrVal.Elem()
	expected := expectedSliceType(wantLeaf, len(v.Shape))
	if dst.Type() != expected {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: destination type %v does not match expected %v", name, dst.Type(), expected), nil)
	}
	outShape := make([]int, len(resolved))
	for i, r := range resolved {
		outShape[i] = r.count
	}
	if dst.IsNil() || dst.Len() != outShape[0] {
		dst.Set(reflect.MakeSlice(dst.Type(), outShape[0], outShape[0]))
	}
	allocateNested(dst, outShape)
	// Walk the resolved ranges and copy elements.
	leafSize := int64(v.Type.Size())
	if err := readSliceWalk(f, v, resolved, v.Shape, 0, leafSize, dst); err != nil {
		return err
	}
	return nil
}

// readSliceWalk recurses through the dimensions, computing the
// absolute flat element offset in the file for each leaf. For
// contiguous slices (step==1) at the leaf dimension it reads a
// whole block; for strided slices it reads element-by-element.
func readSliceWalk(f *File, v *Variable, resolved []resolvedRange, dimShape []int, baseFlat int64, leafSize int64, dst reflect.Value) error {
	if len(resolved) == 0 {
		// Scalar variable — copy one element.
		return readOneLeaf(f, v, baseFlat*leafSize, dst)
	}
	cur := resolved[0]
	// Inner stride in elements (for the rest of the dimensions).
	innerStride := int64(1)
	for _, d := range dimShape[1:] {
		innerStride *= int64(d)
	}
	if len(resolved) == 1 {
		// Innermost dimension. Use fast path if step == 1.
		if cur.step == 1 {
			offset := (baseFlat + int64(cur.start)*innerStride) * leafSize
			if _, err := f.r.Seek(v._offset+offset, io.SeekStart); err != nil {
				return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
			}
			return decodeLeafSlice(v.Type, dst, f.bo, f.r)
		}
		// Strided innermost dim — read element by element.
		for k := 0; k < cur.count; k++ {
			idx := cur.start + k*cur.step
			offset := (baseFlat + int64(idx)*innerStride) * leafSize
			if _, err := f.r.Seek(v._offset+offset, io.SeekStart); err != nil {
				return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
			}
			if err := decodeOneLeaf(v.Type, f.bo, dst.Index(k), f.r); err != nil {
				return err
			}
		}
		return nil
	}
	// Outer dimension — recurse.
	for k := 0; k < cur.count; k++ {
		idx := cur.start + k*cur.step
		newBase := baseFlat + int64(idx)*innerStride
		if err := readSliceWalk(f, v, resolved[1:], dimShape[1:], newBase, leafSize, dst.Index(k)); err != nil {
			return err
		}
	}
	return nil
}

// readOneLeaf reads a single element at the given byte offset.
func readOneLeaf(f *File, v *Variable, byteOffset int64, dst reflect.Value) error {
	if _, err := f.r.Seek(v._offset+byteOffset, io.SeekStart); err != nil {
		return wrap(ErrSeekRequired, fmt.Sprintf("var %q", v.Name), err)
	}
	return decodeOneLeaf(v.Type, f.bo, dst, f.r)
}

// decodeLeafSlice decodes a contiguous block of count leaves into dst.
func decodeLeafSlice(t Type, dst reflect.Value, bo interface {
	Uint16([]byte) uint16
	Uint32([]byte) uint32
	Uint64([]byte) uint64
}, r io.Reader) error {
	count := dst.Len()
	switch t {
	case Byte, Char:
		buf := make([]byte, count)
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			dst.Index(i).SetInt(int64(int8(buf[i])))
		}
	case Short:
		buf := make([]byte, 2*count)
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			dst.Index(i).SetInt(int64(int16(bo.Uint16(buf[2*i : 2*i+2]))))
		}
	case Int:
		buf := make([]byte, 4*count)
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			dst.Index(i).SetInt(int64(int32(bo.Uint32(buf[4*i : 4*i+4]))))
		}
	case Float:
		buf := make([]byte, 4*count)
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			dst.Index(i).SetFloat(float64(math.Float32frombits(bo.Uint32(buf[4*i : 4*i+4]))))
		}
	case Double:
		buf := make([]byte, 8*count)
		if _, err := io.ReadFull(r, buf); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		for i := 0; i < count; i++ {
			dst.Index(i).SetFloat(math.Float64frombits(bo.Uint64(buf[8*i : 8*i+8])))
		}
	default:
		return wrap(ErrUnsupported, fmt.Sprintf("decode type %v", t), nil)
	}
	return nil
}

// decodeOneLeaf reads a single leaf value of the given type.
func decodeOneLeaf(t Type, bo interface {
	Uint16([]byte) uint16
	Uint32([]byte) uint32
	Uint64([]byte) uint64
}, dst reflect.Value, r io.Reader) error {
	switch t {
	case Byte, Char:
		var buf [1]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		dst.SetInt(int64(int8(buf[0])))
	case Short:
		var buf [2]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		dst.SetInt(int64(int16(bo.Uint16(buf[:]))))
	case Int:
		var buf [4]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		dst.SetInt(int64(int32(bo.Uint32(buf[:]))))
	case Float:
		var buf [4]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		dst.SetFloat(float64(math.Float32frombits(bo.Uint32(buf[:]))))
	case Double:
		var buf [8]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return wrap(ErrTruncated, "", isUnexpectedEOF(err))
		}
		dst.SetFloat(math.Float64frombits(bo.Uint64(buf[:])))
	default:
		return wrap(ErrUnsupported, fmt.Sprintf("decode type %v", t), nil)
	}
	return nil
}
