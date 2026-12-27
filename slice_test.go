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

package netcdf3_test

import (
	"path/filepath"
	"reflect"
	"testing"

	netcdf3 "github.com/physicist2018/netcdf3-go"
)

// makeMatrixFile writes a 6x8 float32 variable named "A" with
// predictable contents: A[i][j] = float32(i*10 + j). Returns the
// path.
func makeMatrixFile(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "matrix.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("rows", 6); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("cols", 8); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("A", netcdf3.Float, []string{"rows", "cols"}); err != nil {
		t.Fatal(err)
	}
	data := make([]float32, 6*8)
	for i := 0; i < 6; i++ {
		for j := 0; j < 8; j++ {
			data[i*8+j] = float32(i*10 + j)
		}
	}
	if err := f.WriteVar("A", data); err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

func TestReadSlice2D(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Read A[1:4, 2:6] — a 3x4 sub-matrix.
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 1, Stop: 4},
		{Start: 2, Stop: 6},
	}, &dst); err != nil {
		t.Fatalf("ReadSlice: %v", err)
	}
	want := [][]float32{
		{12, 13, 14, 15},
		{22, 23, 24, 25},
		{32, 33, 34, 35},
	}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("got %v\nwant %v", dst, want)
	}
}

func TestReadSliceFullAxis(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Read A[:, 2:6] — full first axis, sub-range on second.
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{},                  // full axis 0
		{Start: 2, Stop: 6}, // sub-range on axis 1
	}, &dst); err != nil {
		t.Fatal(err)
	}
	if len(dst) != 6 {
		t.Fatalf("outer len = %d, want 6", len(dst))
	}
	for i := 0; i < 6; i++ {
		want := []float32{float32(i*10 + 2), float32(i*10 + 3), float32(i*10 + 4), float32(i*10 + 5)}
		if !reflect.DeepEqual(dst[i], want) {
			t.Errorf("row %d: got %v, want %v", i, dst[i], want)
		}
	}
}

func TestReadSliceRowOnly(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Read just one row as a 1D slice — but ReadSlice always
	// returns the variable's full rank. To get a 1D result you
	// request the full axis 1 and a sub-range on axis 0 with
	// count==1, which still returns a 2D structure with outer
	// length 1.
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 3, Stop: 4}, // one row
		{},                  // full second axis
	}, &dst); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{{30, 31, 32, 33, 34, 35, 36, 37}}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("got %v, want %v", dst, want)
	}
}

func TestReadSliceStrided(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Read A[0:6:2, 0:8:3] — every 2nd row, every 3rd column.
	// Expected elements: A[0][0], A[0][3], A[0][6]
	//                    A[2][0], A[2][3], A[2][6]
	//                    A[4][0], A[4][3], A[4][6]
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 0, Stop: 6, Step: 2},
		{Start: 0, Stop: 8, Step: 3},
	}, &dst); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{
		{0, 3, 6},
		{20, 23, 26},
		{40, 43, 46},
	}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("got %v\nwant %v", dst, want)
	}
}

func TestReadSliceStridedInnerOnly(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Stride on inner dimension only — the contiguous fast path
	// is for the innermost dim, so this exercises the element-by-
	// element path.
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 0, Stop: 2}, // full on outer
		{Start: 0, Stop: 8, Step: 2},
	}, &dst); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{
		{0, 2, 4, 6},
		{10, 12, 14, 16},
	}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("got %v\nwant %v", dst, want)
	}
}

func TestReadSliceNegativeStep(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Reverse one row: A[2:3, 7:-1:-1] reads row 2 in reverse.
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 2, Stop: 3},
		{Start: 7, Stop: -1, Step: -1},
	}, &dst); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{{27, 26, 25, 24, 23, 22, 21, 20}}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("got %v, want %v", dst, want)
	}
}

func TestReadSlicePreSizedDst(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Pre-allocate dst with the correct shape.
	dst := make([][]float32, 2)
	for i := range dst {
		dst[i] = make([]float32, 3)
	}
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 1, Stop: 3},
		{Start: 2, Stop: 5},
	}, &dst); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{
		{12, 13, 14},
		{22, 23, 24},
	}
	if !reflect.DeepEqual(dst, want) {
		t.Errorf("got %v, want %v", dst, want)
	}
}

func TestReadSliceErrors(t *testing.T) {
	path := makeMatrixFile(t)

	f, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	// Too many ranges.
	var dst [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 0, Stop: 1},
		{Start: 0, Stop: 1},
		{Start: 0, Stop: 1}, // 3rd range, var has 2 dims
	}, &dst); err == nil {
		t.Error("expected error for too many ranges")
	}

	// Start out of range.
	var dst2 [][]float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 100, Stop: 200},
	}, &dst2); err == nil {
		t.Error("expected error for out-of-range start")
	}

	// Unknown variable.
	var dst3 [][]float32
	if err := f.ReadSlice("ghost", nil, &dst3); err == nil {
		t.Error("expected error for unknown variable")
	}

	// Wrong dst type.
	var wrong []float32
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 0, Stop: 1},
		{Start: 0, Stop: 1},
	}, &wrong); err == nil {
		t.Error("expected error for wrong dst type")
	}

	// Non-pointer dst.
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 0, Stop: 1},
	}, dst); err == nil {
		t.Error("expected error for non-pointer dst")
	}

	// Nil dst pointer.
	if err := f.ReadSlice("A", []netcdf3.Range{
		{Start: 0, Stop: 1},
	}, (*[][]float32)(nil)); err == nil {
		t.Error("expected error for nil dst")
	}
}

// TestReadSlice3D exercises the 3D path.
func TestReadSlice3D(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cube.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("z", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("V", netcdf3.Float, []string{"z", "y", "x"}); err != nil {
		t.Fatal(err)
	}
	data := make([]float32, 3*4*5)
	for i := range data {
		data[i] = float32(i)
	}
	if err := f.WriteVar("V", data); err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()

	// Read V[1:3, 1:3, 2:5] — 2x2x3 sub-cube.
	var dst [][][]float32
	if err := f2.ReadSlice("V", []netcdf3.Range{
		{Start: 1, Stop: 3},
		{Start: 1, Stop: 3},
		{Start: 2, Stop: 5},
	}, &dst); err != nil {
		t.Fatal(err)
	}
	if len(dst) != 2 || len(dst[0]) != 2 || len(dst[0][0]) != 3 {
		t.Fatalf("shape = %dx%dx%d, want 2x2x3", len(dst), len(dst[0]), len(dst[0][0]))
	}
	// Spot-check: V[1][1][2] = 1*20 + 1*5 + 2 = 27
	if dst[0][0][0] != 27 {
		t.Errorf("dst[0][0][0] = %v, want 27", dst[0][0][0])
	}
	// V[2][2][4] = 2*20 + 2*5 + 4 = 54
	if dst[1][1][2] != 54 {
		t.Errorf("dst[1][1][2] = %v, want 54", dst[1][1][2])
	}
}
