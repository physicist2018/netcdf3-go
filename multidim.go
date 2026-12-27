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

// This file adds support for multi-dimensional Go slices to the
// netcdf3 package. The flat WriteVar / ReadVar helpers in array.go
// require the caller to manage row-major flattening themselves;
// the methods here do it automatically.
//
// Usage:
//
//	// 3x4 matrix of float32
//	data := [][]float32{{1,2,3,4},{5,6,7,8},{9,10,11,12}}
//	f.WriteVarN("temperature", data)
//
//	var out [][]float32
//	f.ReadVarN("temperature", &out)
//	// out == data
//
// The element type must be one of int8, int16, int32, float32 or
// float64, matching the variable's NetCDF type. The outer slice
// length must equal the variable's first dimension; each inner
// slice length must equal the next dimension; and so on. Rank is
// arbitrary: []int32, [][]int32, [][][]int32, [][][][]int32 all
// work, provided the element count matches v.Size() and the inner
// slice lengths are consistent with v.Shape.
//
// Row-major layout is used to match the C reference library: for a
// variable with shape [3, 4], the on-disk order is
//
//	data[0][0], data[0][1], data[0][2], data[0][3],
//	data[1][0], data[1][1], ..., data[2][3].

// elemConstraint is the set of Go element types supported by the
// multi-dimensional helpers. It matches the typedElement set in
// array.go; only references to specific types are made via
// reflection.
type elemConstraint interface {
	~int8 | ~int16 | ~int32 | ~float32 | ~float64
}

// ndSliceConstraint lets the caller pass []T, [][]T, [][][]T, etc.
// Go's reflect package is used at runtime to walk the slice
// hierarchy; compile-time type-checking is limited to "slice of
// supported element type".
//
// We can't write [][]T as a Go type parameter because the inner
// rank is part of the type, but a constraint of "any slice whose
// element type satisfies elemConstraint" can be expressed as
// `interface{ ~[]E | ~[][]E | ~[][][]E | ... }`. Since that requires
// listing every rank explicitly, we accept `any` at the API
// boundary and dispatch with reflection.

// WriteVarN stores a multi-dimensional Go slice as the variable
// named name. The variable must already be declared via DefVar, and
// the total element count must equal v.Size().
//
// data must be a slice (any rank) whose leaf element type is one of
// int8, int16, int32, float32 or float64 and matches v.Type. Inner
// slice lengths must be consistent — for a variable with shape
// [3, 4] only a [][]T with length 3 and each inner slice of length
// 4 (or any combination whose flat element count is 12) is
// accepted.
func (f *File) WriteVarN(name string, data any) error {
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
	flat, rank, shape, err := flattenAny(data)
	if err != nil {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	if err := checkShapeMatch(v.Shape, rank, shape); err != nil {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	leafType := leafElemType(data)
	if t := ncLeafType(leafType); t != v.Type {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: declared %v, slice element %v", name, v.Type, t), nil)
	}
	// Encode using the existing flat path.
	switch s := flat.(type) {
	case []int8:
		return f.WriteVar(name, s)
	case []int16:
		return f.WriteVar(name, s)
	case []int32:
		return f.WriteVar(name, s)
	case []float32:
		return f.WriteVar(name, s)
	case []float64:
		return f.WriteVar(name, s)
	}
	return wrap(ErrUnsupported, fmt.Sprintf("var %q: unsupported element type", name), nil)
}

// ReadVarN reads the whole variable into *dataPtr. *dataPtr must be
// a non-nil pointer to a slice of the appropriate element type and
// rank. The slice's shape is taken from the variable's declared
// dimensions; *dataPtr's existing shape is ignored. Pass a nil
// slice to have ReadVarN allocate the entire nested structure.
func (f *File) ReadVarN(name string, dataPtr any) error {
	return f.readVarN(name, dataPtr, 0)
}

// ReadAtVarN is the partial-read counterpart of ReadVarN. start is
// the flat element index at which to begin reading.
func (f *File) ReadAtVarN(name string, dataPtr any, start int) error {
	return f.readVarN(name, dataPtr, start)
}

func (f *File) readVarN(name string, dataPtr any, start int) error {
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
	// Resolve the expected element type from the variable.
	wantLeaf := ncToGoLeaf(v.Type)
	if wantLeaf == nil {
		return wrap(ErrUnsupported, fmt.Sprintf("var %q: type %v", name, v.Type), nil)
	}
	// Read the flat slice first via the existing typed helpers.
	total := v.Size()
	if start < 0 || start > total {
		return wrap(ErrShapeMismatch, fmt.Sprintf("var %q: start %d out of [0,%d]", name, start, total), nil)
	}
	count := total - start
	flatPtr := reflect.New(reflect.SliceOf(wantLeaf))
	flatPtr.Elem().Set(reflect.MakeSlice(reflect.SliceOf(wantLeaf), count, count))
	if err := readFlatFromVar(f, v, flatPtr.Interface(), start); err != nil {
		return err
	}
	flat := flatPtr.Elem()
	// Now unflatten into *dataPtr.
	if err := unflattenInto(dataPtr, flat, v.Shape); err != nil {
		return wrap(ErrTypeMismatch, fmt.Sprintf("var %q: %v", name, err), nil)
	}
	return nil
}

// readFlatFromVar dispatches to the typed ReadAtVar helpers via
// reflection on the concrete slice type.
func readFlatFromVar(f *File, v *Variable, flatPtr any, start int) error {
	switch p := flatPtr.(type) {
	case *[]int8:
		return f.ReadAtVar(v.Name, p, start)
	case *[]int16:
		return f.ReadAtVar(v.Name, p, start)
	case *[]int32:
		return f.ReadAtVar(v.Name, p, start)
	case *[]float32:
		return f.ReadAtVar(v.Name, p, start)
	case *[]float64:
		return f.ReadAtVar(v.Name, p, start)
	}
	return fmt.Errorf("internal: unsupported flat slice type %T", flatPtr)
}

// flattenAny walks an arbitrarily-nested Go slice and returns a flat
// []T of the leaf element type, plus the rank and per-dimension
// lengths of the top-level structure (the lengths of inner slices
// beyond the first inner level are not checked here — they must be
// uniform, and unflatten handles verification at read time).
func flattenAny(v any) (flat any, rank int, shape []int, err error) {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil, 0, nil, fmt.Errorf("nil data")
	}
	if rv.Kind() != reflect.Slice {
		return nil, 0, nil, fmt.Errorf("expected slice, got %v", rv.Kind())
	}
	rank = sliceRank(rv.Type())
	shape = make([]int, rank)
	// Top-level length.
	shape[0] = rv.Len()
	// Inner lengths: pick the first non-empty inner slice at each
	// level; we don't verify uniformity here (write path trusts
	// the caller; read path will reject mismatched shapes).
	if rank > 1 {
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
	}
	leafType := rv.Type().Elem()
	for lvl := 1; lvl < rank; lvl++ {
		leafType = leafType.Elem()
	}
	if !isSupportedLeaf(leafType.Kind()) {
		return nil, 0, nil, fmt.Errorf("unsupported element type %v", leafType)
	}
	flat = flattenValue(rv)
	return flat, rank, shape, nil
}

// flattenValue recursively flattens a reflect.Value into a flat
// slice of the leaf type. Returns nil for invalid / nil values.
func flattenValue(rv reflect.Value) any {
	if !rv.IsValid() || rv.Kind() != reflect.Slice {
		return nil
	}
	leaf := leafElemTypeFromValue(rv)
	switch leaf.Kind() {
	case reflect.Int8:
		out := make([]int8, 0, rv.Len())
		flattenInto(rv, &out)
		return out
	case reflect.Int16:
		out := make([]int16, 0, rv.Len())
		flattenInto(rv, &out)
		return out
	case reflect.Int32:
		out := make([]int32, 0, rv.Len())
		flattenInto(rv, &out)
		return out
	case reflect.Float32:
		out := make([]float32, 0, rv.Len())
		flattenInto(rv, &out)
		return out
	case reflect.Float64:
		out := make([]float64, 0, rv.Len())
		flattenInto(rv, &out)
		return out
	}
	return nil
}

func flattenInto(rv reflect.Value, out any) {
	switch dst := out.(type) {
	case *[]int8:
		flattenI8(rv, dst)
	case *[]int16:
		flattenI16(rv, dst)
	case *[]int32:
		flattenI32(rv, dst)
	case *[]float32:
		flattenF32(rv, dst)
	case *[]float64:
		flattenF64(rv, dst)
	}
}

// flattenI8 recursively appends int8 leaves to *out.
func flattenI8(rv reflect.Value, out *[]int8) {
	if rv.Kind() != reflect.Slice {
		if rv.Kind() == reflect.Int8 {
			*out = append(*out, int8(rv.Int()))
		}
		return
	}
	for i := 0; i < rv.Len(); i++ {
		flattenI8(rv.Index(i), out)
	}
}

func flattenI16(rv reflect.Value, out *[]int16) {
	if rv.Kind() != reflect.Slice {
		if rv.Kind() == reflect.Int16 {
			*out = append(*out, int16(rv.Int()))
		}
		return
	}
	for i := 0; i < rv.Len(); i++ {
		flattenI16(rv.Index(i), out)
	}
}

func flattenI32(rv reflect.Value, out *[]int32) {
	if rv.Kind() != reflect.Slice {
		if rv.Kind() == reflect.Int32 {
			*out = append(*out, int32(rv.Int()))
		}
		return
	}
	for i := 0; i < rv.Len(); i++ {
		flattenI32(rv.Index(i), out)
	}
}

func flattenF32(rv reflect.Value, out *[]float32) {
	if rv.Kind() != reflect.Slice {
		if rv.Kind() == reflect.Float32 {
			*out = append(*out, float32(rv.Float()))
		}
		return
	}
	for i := 0; i < rv.Len(); i++ {
		flattenF32(rv.Index(i), out)
	}
}

func flattenF64(rv reflect.Value, out *[]float64) {
	if rv.Kind() != reflect.Slice {
		if rv.Kind() == reflect.Float64 {
			*out = append(*out, rv.Float())
		}
		return
	}
	for i := 0; i < rv.Len(); i++ {
		flattenF64(rv.Index(i), out)
	}
}

// unflattenInto populates *dataPtr with the contents of flat,
// reshaped to match shape. *dataPtr must be a non-nil pointer to a
// slice with the appropriate leaf element type and rank. If *dataPtr
// is nil, the full nested structure is allocated.
func unflattenInto(dataPtr any, flat reflect.Value, shape []int) error {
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
	leaf := leafElemTypeFromValue(flat)
	expected := expectedSliceType(leaf, len(shape))
	if dst.Type() != expected {
		return fmt.Errorf("destination type %v does not match expected %v", dst.Type(), expected)
	}
	// Allocate the full nested structure if dst is nil or its
	// outer length doesn't match. Use the variable's shape.
	if dst.Kind() == reflect.Slice {
		if dst.IsNil() || dst.Len() != shape[0] {
			dst.Set(reflect.MakeSlice(expected, shape[0], shape[0]))
		}
	}
	if err := validateShape(dst, shape); err != nil {
		return err
	}
	// Allocate inner slices if any is nil.
	allocateNested(dst, shape)
	// Copy flat elements in.
	idx := 0
	copyFlat(dst, flat, &idx)
	return nil
}

// expectedSliceType returns the reflect.Type of [][][]...T with the
// given rank (rank==1 returns []T).
func expectedSliceType(leaf reflect.Type, rank int) reflect.Type {
	t := leaf
	for i := 0; i < rank; i++ {
		t = reflect.SliceOf(t)
	}
	return t
}

// validateShape checks that the existing dst matches shape, or that
// it is empty (nil or zero-length outer slice). Returns nil if
// allocation can proceed.
func validateShape(dst reflect.Value, shape []int) error {
	if dst.Kind() != reflect.Slice {
		return fmt.Errorf("destination is not a slice")
	}
	if dst.Len() == 0 {
		return nil
	}
	if dst.Len() != shape[0] {
		return fmt.Errorf("destination outer length %d, expected %d", dst.Len(), shape[0])
	}
	if len(shape) == 1 {
		return nil
	}
	for i := 0; i < dst.Len(); i++ {
		inner := dst.Index(i)
		if inner.Kind() != reflect.Slice {
			return fmt.Errorf("destination rank mismatch at outer index %d", i)
		}
		if err := validateShape(inner, shape[1:]); err != nil {
			return err
		}
	}
	return nil
}

// allocateNested walks dst and allocates any nil inner slices so
// that the structure matches shape.
func allocateNested(dst reflect.Value, shape []int) {
	if len(shape) <= 1 {
		return
	}
	innerType := dst.Type().Elem()
	for i := 0; i < dst.Len(); i++ {
		inner := dst.Index(i)
		if inner.Kind() == reflect.Slice && inner.IsNil() {
			inner.Set(reflect.MakeSlice(innerType, shape[1], shape[1]))
		} else if inner.Kind() == reflect.Slice && inner.Len() != shape[1] {
			// Re-shape: allocate new inner slice of correct length.
			inner.Set(reflect.MakeSlice(innerType, shape[1], shape[1]))
		}
		allocateNested(inner, shape[1:])
	}
}

// copyFlat recursively copies elements from flat into dst in
// row-major order.
func copyFlat(dst, flat reflect.Value, idx *int) {
	if dst.Kind() != reflect.Slice {
		// Leaf — copy one element.
		switch dst.Kind() {
		case reflect.Int8:
			dst.SetInt(int64(flat.Index(*idx).Int()))
		case reflect.Int16:
			dst.SetInt(int64(flat.Index(*idx).Int()))
		case reflect.Int32:
			dst.SetInt(int64(flat.Index(*idx).Int()))
		case reflect.Float32:
			dst.SetFloat(flat.Index(*idx).Float())
		case reflect.Float64:
			dst.SetFloat(flat.Index(*idx).Float())
		}
		*idx++
		return
	}
	for i := 0; i < dst.Len(); i++ {
		copyFlat(dst.Index(i), flat, idx)
	}
}

// --- helpers ----------------------------------------------------

// sliceRank returns the slice nesting depth: []T -> 1, [][]T -> 2, ...
func sliceRank(t reflect.Type) int {
	r := 0
	for t.Kind() == reflect.Slice {
		r++
		t = t.Elem()
	}
	return r
}

// leafElemType returns the leaf element type of an arbitrarily-nested
// slice value passed as `any`. Panics on non-slice input.
func leafElemType(v any) reflect.Type {
	return leafElemTypeFromValue(reflect.ValueOf(v))
}

// leafElemTypeFromValue is the reflect.Value-based version.
func leafElemTypeFromValue(rv reflect.Value) reflect.Type {
	t := rv.Type()
	for t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	return t
}

// isSupportedLeaf reports whether k is one of the supported leaf
// kinds (int8/int16/int32/float32/float64).
func isSupportedLeaf(k reflect.Kind) bool {
	switch k {
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

// ncLeafType returns the NetCDF Type for a leaf reflect.Type.
func ncLeafType(t reflect.Type) Type {
	switch t.Kind() {
	case reflect.Int8:
		return Byte
	case reflect.Int16:
		return Short
	case reflect.Int32:
		return Int
	case reflect.Float32:
		return Float
	case reflect.Float64:
		return Double
	}
	return 0
}

// ncToGoLeaf returns the reflect.Type for a given NetCDF Type.
func ncToGoLeaf(t Type) reflect.Type {
	switch t {
	case Byte, Char:
		return reflect.TypeOf(int8(0))
	case Short:
		return reflect.TypeOf(int16(0))
	case Int:
		return reflect.TypeOf(int32(0))
	case Float:
		return reflect.TypeOf(float32(0))
	case Double:
		return reflect.TypeOf(float64(0))
	}
	return nil
}

// checkShapeMatch verifies that the slice rank and per-dimension
// lengths are consistent with the variable's declared shape. If
// shape[i] == -1 (unknown at the time of flattening — e.g. empty
// outer slice), that level is not checked.
func checkShapeMatch(varShape []int, rank int, sliceShape []int) error {
	if rank != len(varShape) {
		return fmt.Errorf("variable rank %d, slice rank %d", len(varShape), rank)
	}
	expected := 1
	for _, d := range varShape {
		expected *= d
	}
	// Recompute flat element count from slice.
	flatCount := 1
	known := true
	for i, d := range sliceShape {
		if d < 0 {
			known = false
			break
		}
		if i == 0 {
			flatCount = d
		} else {
			flatCount *= d
		}
	}
	if known && flatCount != expected {
		return fmt.Errorf("element count %d does not match variable size %d", flatCount, expected)
	}
	// Verify per-dimension lengths where known.
	if known {
		for i, d := range sliceShape {
			if d >= 0 && d != varShape[i] {
				return fmt.Errorf("dimension %d: slice length %d, variable shape %d", i, d, varShape[i])
			}
		}
	}
	return nil
}
