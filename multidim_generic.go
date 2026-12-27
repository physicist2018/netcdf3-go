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
	"reflect"
)

// Generic counterparts of WriteVarN / ReadVarN / ReadAtVarN. The leaf
// element type T is fixed at compile time (it must satisfy ncElem);
// the slice nesting depth (rank) is still discovered at runtime via
// reflection because Go does not allow "[]T of any rank" as a type
// parameter.
//
// The benefit over the any-dispatching API is that the leaf element
// type is checked at compile time, so passing, say, []float64 into a
// variable declared as Double is rejected by `go build` instead of
// failing at runtime with ErrTypeMismatch. The slice *structure* is
// still validated at runtime.
//
// Example:
//
//	// Compile-time checked: []float64 must match Float/Double.
//	matrix := [][]float32{{1, 2, 3}, {4, 5, 6}}
//	if err := f.WriteVarNG("temperature", matrix); err != nil { ... }
//
//	var out [][]float32
//	if err := f.ReadVarNG("temperature", &out); err != nil { ... }

// WriteVarNG is the type-safe counterpart of WriteVarN.
//
// data must be a slice (any rank) whose leaf element type is T (one
// of int8, int16, int32, float32, float64) and matches the variable's
// declared NetCDF type. Inner slice lengths must be consistent with
// the variable's Shape.
func (f *File) WriteVarNG[T ncElem](name string, data any) error {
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
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, slice element %v", name, v.Type, ncT), nil)
	}
	rank, shape, err := checkAndShape(data, v.Shape)
	if err != nil {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	// Flatten via a single, type-parameterised path. This replaces
	// the five parallel flattenI8..flattenF64 implementations.
	flat, err := flattenValueG[T](reflect.ValueOf(data))
	if err != nil {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	if len(flat) != v.Size() {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: got %d elements, want %d", name, len(flat), v.Size()), nil)
	}
	// rank/shape have already been validated against v.Shape.
	_ = rank
	_ = shape
	encodeInto(f.bo, f.dataBlocks, v, ncT, flat)
	return nil
}

// ReadVarNG is the type-safe counterpart of ReadVarN.
//
// *dataPtr must be a non-nil pointer to a slice of arbitrary rank
// (e.g. *[]T, *[][]T, *[][][]T) whose leaf element type is T. Pass a
// nil slice to have ReadVarNG allocate the entire nested structure
// matching the variable's declared Shape.
func (f *File) ReadVarNG[T ncElem](name string, dataPtr any) error {
	return f.readVarNG[T](name, dataPtr, 0)
}

// ReadAtVarNG is the type-safe counterpart of ReadAtVarN. start is
// the flat element index at which to begin reading.
func (f *File) ReadAtVarNG[T ncElem](name string, dataPtr any, start int) error {
	return f.readVarNG[T](name, dataPtr, start)
}

func (f *File) readVarNG[T ncElem](name string, dataPtr any, start int) error {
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
	ncT := ncTypeOf[T]()
	if !checkTypeMatch(v.Type, ncT) {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, slice element %v", name, v.Type, ncT), nil)
	}
	total := v.Size()
	if start < 0 || start > total {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: start %d out of [0,%d]", name, start, total), nil)
	}
	count := total - start
	// Allocate a flat []T of the correct length, read into it via
	// decodeInto (which already understands ncElem-encoded bytes),
	// then unflatten into the caller's nested structure.
	flat := make([]T, count)
	if err := decodeInto(f.bo, f.r, v, ncT, flat, start); err != nil {
		return err
	}
	if err := unflattenIntoT[T](dataPtr, flat, v.Shape); err != nil {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	return nil
}

// --- generic helpers -----------------------------------------------

// checkAndShape validates that data is a slice whose leaf element
// type is T's underlying reflect.Type, returns its rank and a
// best-effort per-dimension shape (using the first non-empty inner
// slice at each level; full shape consistency is verified by the
// caller against v.Shape).
func checkAndShape(data any, varShape []int) (rank int, shape []int, err error) {
	rv := reflect.ValueOf(data)
	if !rv.IsValid() {
		return 0, nil, fmt.Errorf("nil data")
	}
	if rv.Kind() != reflect.Slice {
		return 0, nil, fmt.Errorf("expected slice, got %v", rv.Kind())
	}
	rank = sliceRank(rv.Type())
	shape = make([]int, rank)
	shape[0] = rv.Len()
	for lvl := 1; lvl < rank; lvl++ {
		shape[lvl] = -1
		cur := rv
		for k := 0; k < lvl; k++ {
			if cur.Len() == 0 {
				cur = reflect.Zero(cur.Type().Elem())
				continue
			}
			cur = cur.Index(0)
		}
		if cur.Kind() == reflect.Slice {
			shape[lvl] = cur.Len()
		}
	}
	// Compare rank with the variable's declared rank. We do it here
	// for a friendlier error message.
	if rank != len(varShape) {
		return rank, shape, fmt.Errorf("variable rank %d, slice rank %d", len(varShape), rank)
	}
	// Verify per-dim lengths where known.
	for i, d := range shape {
		if d >= 0 && d != varShape[i] {
			return rank, shape, fmt.Errorf("dimension %d: slice length %d, variable shape %d", i, d, varShape[i])
		}
	}
	// Compute flat element count from known shape values.
	if rank > 0 {
		expected := 1
		for _, d := range varShape {
			expected *= d
		}
		known := true
		flat := 1
		for i, d := range shape {
			if d < 0 {
				known = false
				break
			}
			if i == 0 {
				flat = d
			} else {
				flat *= d
			}
		}
		if known && flat != expected {
			return rank, shape, fmt.Errorf("element count %d does not match variable size %d", flat, expected)
		}
	}
	return rank, shape, nil
}

// flattenValueG walks an arbitrarily-nested reflect.Value and appends
// leaf elements to a []T. This single generic implementation replaces
// the five parallel flattenI8..flattenF64 functions in multidim.go.
//
// The leaf type is taken from T's underlying reflect.Kind; an
// internal consistency check rejects values that don't match T.
func flattenValueG[T ncElem](rv reflect.Value) ([]T, error) {
	wantKind := reflectKindOf[T]()
	out := make([]T, 0, rv.Len())
	var walk func(rv reflect.Value) error
	walk = func(rv reflect.Value) error {
		if !rv.IsValid() {
			return nil
		}
		if rv.Kind() == reflect.Slice {
			for i := 0; i < rv.Len(); i++ {
				if err := walk(rv.Index(i)); err != nil {
					return err
				}
			}
			return nil
		}
		// Leaf.
		if rv.Kind() != wantKind {
			return fmt.Errorf("unsupported leaf kind %v, want %v", rv.Kind(), wantKind)
		}
		switch any(rv.Interface()).(type) {
		case int8:
			out = append(out, any(rv.Interface()).(T))
		case int16:
			out = append(out, any(rv.Interface()).(T))
		case int32:
			out = append(out, any(rv.Interface()).(T))
		case float32:
			out = append(out, any(rv.Interface()).(T))
		case float64:
			out = append(out, any(rv.Interface()).(T))
		}
		return nil
	}
	if err := walk(rv); err != nil {
		return nil, err
	}
	return out, nil
}

// reflectKindOf returns the reflect.Kind corresponding to T's
// underlying kind.
func reflectKindOf[T ncElem]() reflect.Kind {
	var zero T
	switch any(zero).(type) {
	case int8:
		return reflect.Int8
	case int16:
		return reflect.Int16
	case int32:
		return reflect.Int32
	case float32:
		return reflect.Float32
	case float64:
		return reflect.Float64
	}
	return reflect.Invalid
}

// unflattenIntoT populates *dataPtr with the contents of flat,
// reshaped to match shape. *dataPtr must be a non-nil pointer to a
// slice of rank matching shape. If *dataPtr is nil the full nested
// structure is allocated.
//
// This is a type-parameterised version of the existing
// unflattenInto (which lives in multidim.go). It is used by the
// generic N-dimensional helpers. The two implementations could be
// merged once the any-dispatching API is retired, but they currently
// coexist so that neither version depends on the other.
func unflattenIntoT[T ncElem](dataPtr any, flat []T, shape []int) error {
	if dataPtr == nil {
		return fmt.Errorf("nil destination pointer")
	}
	ptrVal := reflect.ValueOf(dataPtr)
	if ptrVal.Kind() != reflect.Ptr {
		return fmt.Errorf("destination must be a pointer, got %T", dataPtr)
	}
	dst := ptrVal.Elem()
	if !dst.CanSet() {
		return fmt.Errorf("destination is not settable")
	}
	wantKind := reflectKindOf[T]()
	// dst's leaf must match T's kind.
	leaf := leafElemTypeFromValue(dst)
	if leaf.Kind() != wantKind {
		return fmt.Errorf("destination leaf kind %v does not match expected %v", leaf.Kind(), wantKind)
	}
	if len(shape) == 0 {
		// Scalar variable — copy the single element directly.
		if dst.Kind() == reflect.Slice && dst.Len() == 0 {
			dst.Set(reflect.MakeSlice(dst.Type(), 1, 1))
		}
		if dst.Kind() == reflect.Slice {
			dst.Index(0).Set(reflect.ValueOf(flat[0]))
		} else {
			dst.Set(reflect.ValueOf(flat[0]))
		}
		return nil
	}
	if dst.Kind() != reflect.Slice {
		return fmt.Errorf("destination rank mismatch: want slice, got %v", dst.Kind())
	}
	if dst.IsNil() || dst.Len() != shape[0] {
		dst.Set(reflect.MakeSlice(dst.Type(), shape[0], shape[0]))
	}
	allocateNested(dst, shape)
	idx := 0
	copyFlatT[T](dst, flat, &idx)
	return nil
}

// copyFlatT recursively copies elements from flat into dst in
// row-major order. dst's leaf element type must be T.
func copyFlatT[T ncElem](dst reflect.Value, flat []T, idx *int) {
	if dst.Kind() != reflect.Slice {
		if *idx >= len(flat) {
			return
		}
		dst.Set(reflect.ValueOf(flat[*idx]))
		*idx++
		return
	}
	for i := 0; i < dst.Len(); i++ {
		copyFlatT[T](dst.Index(i), flat, idx)
	}
}
