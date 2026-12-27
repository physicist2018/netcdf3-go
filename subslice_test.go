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

// TestSubSliceWrite verifies that sub-slices (a slice expression
// like cube[1:3] or matrix[:, 2:5]) can be written via the
// multi-dimensional API when the variable is declared with a
// matching smaller shape.
func TestSubSliceWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subslice.nc")

	// 4x4 matrix in memory.
	full := [][]float32{
		{1, 2, 3, 4},
		{5, 6, 7, 8},
		{9, 10, 11, 12},
		{13, 14, 15, 16},
	}

	// We will write a 2x2 sub-matrix into a variable declared as
	// shape [2, 2] (rows 1:3, cols 1:3 of full).
	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("sub", netcdf3.Float, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	sub := full[1:3]
	for i := range sub {
		sub[i] = sub[i][1:3]
	}
	// sub == [[6,7],[10,11]]
	if err := f.WriteVarN("sub", sub); err != nil {
		t.Fatalf("WriteVarN sub: %v", err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	// Read back.
	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()
	var got [][]float32
	if err := f2.ReadVarN("sub", &got); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{{6, 7}, {10, 11}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestSubSliceShapeMismatch verifies that a sub-slice whose shape
// doesn't match the variable's declared shape is rejected.
func TestSubSliceShapeMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mismatch.nc")

	full := [][]float32{
		{1, 2, 3, 4},
		{5, 6, 7, 8},
		{9, 10, 11, 12},
		{13, 14, 15, 16},
	}

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("v", netcdf3.Float, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	// Sub-slice that doesn't match the [4, 4] declaration.
	if err := f.WriteVarN("v", full[:2]); err == nil {
		t.Error("expected shape mismatch for outer sub-slice")
	}
	f.Close()
}

// TestSubSlice3D verifies the same for a 3D array.
func TestSubSlice3D(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub3d.nc")

	// 4x3x2 cube in memory.
	full := [][][]float32{}
	for z := 0; z < 4; z++ {
		plane := [][]float32{}
		for y := 0; y < 3; y++ {
			row := []float32{}
			for x := 0; x < 2; x++ {
				row = append(row, float32(z*100+y*10+x))
			}
			plane = append(plane, row)
		}
		full = append(full, plane)
	}

	// Declare a 2x3x2 variable (slice off the first z-plane).
	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("z", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("cube", netcdf3.Float, []string{"z", "y", "x"}); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteVarN("cube", full[1:3]); err != nil {
		t.Fatalf("WriteVarN: %v", err)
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
	var got [][][]float32
	if err := f2.ReadVarN("cube", &got); err != nil {
		t.Fatal(err)
	}
	want := [][][]float32{
		{{100, 101}, {110, 111}, {120, 121}},
		{{200, 201}, {210, 211}, {220, 221}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

// TestSubSliceNoMutation verifies that WriteVarN does not modify the
// caller's input data. Sub-slices typically alias a backing array,
// so the caller expects the helper to copy values rather than
// rewrite them in place.
func TestSubSliceNoMutation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nomut.nc")

	// Backing array: 4x4 of float32.
	original := [][]float32{
		{1, 2, 3, 4},
		{5, 6, 7, 8},
		{9, 10, 11, 12},
		{13, 14, 15, 16},
	}
	// Snapshot for comparison after the write.
	snapshot := make([][]float32, len(original))
	for i := range original {
		snapshot[i] = append([]float32(nil), original[i]...)
	}

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("sub", netcdf3.Float, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	// Build a [2][2] view via sub-slicing. This shares backing
	// memory with `original`; if WriteVarN mutated in place, the
	// changes would be visible in `original` too.
	view := [][]float32{
		original[1][1:3],
		original[2][1:3],
	}
	if err := f.WriteVarN("sub", view); err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	for i := range original {
		if !reflect.DeepEqual(original[i], snapshot[i]) {
			t.Errorf("aliasing detected: row %d mutated from %v to %v", i, snapshot[i], original[i])
		}
	}
}
