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
	"math"
	"path/filepath"
	"reflect"
	"testing"

	netcdf3 "github.com/physicist2018/netcdf3-go"
)

// TestGenericMultiDimRoundTrip exercises the new generic
// WriteVarNG / ReadVarNG helpers for a representative selection of
// shapes, ranks and element types.
func TestGenericMultiDimRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "multidim_g.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("z", 2); err != nil {
		t.Fatal(err)
	}

	// 3D float32: shape [2, 3, 2].
	if _, err := f.DefVar("f3d", netcdf3.Float, []string{"y", "x", "z"}); err != nil {
		t.Fatal(err)
	}
	f3d := [][][]float32{
		{{1, 2}, {3, 4}, {5, 6}},
		{{7, 8}, {9, 10}, {11, 12}},
	}
	if err := f.WriteVarNG[float32]("f3d", f3d); err != nil {
		t.Fatalf("WriteVarNG f3d: %v", err)
	}

	// 2D int32: shape [3, 2].
	if _, err := f.DefVar("i2d", netcdf3.Int, []string{"x", "y"}); err != nil {
		t.Fatal(err)
	}
	i2d := [][]int32{
		{1, -1},
		{2, -2},
		{3, -3},
	}
	if err := f.WriteVarNG[int32]("i2d", i2d); err != nil {
		t.Fatalf("WriteVarNG i2d: %v", err)
	}

	// 1D float64: shape [3].
	if _, err := f.DefVar("f1d", netcdf3.Double, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	f1d := []float64{math.Pi, math.E, math.Sqrt2}
	if err := f.WriteVarNG[float64]("f1d", f1d); err != nil {
		t.Fatalf("WriteVarNG f1d: %v", err)
	}

	// 2D int16: shape [2, 3].
	if _, err := f.DefVar("s2d", netcdf3.Short, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	s2d := [][]int16{
		{-100, 0, 100},
		{200, 300, 400},
	}
	if err := f.WriteVarNG[int16]("s2d", s2d); err != nil {
		t.Fatalf("WriteVarNG s2d: %v", err)
	}

	// 3D int8: shape [2, 3, 2].
	if _, err := f.DefVar("b3d", netcdf3.Byte, []string{"y", "x", "z"}); err != nil {
		t.Fatal(err)
	}
	b3d := [][][]int8{
		{{-1, 2}, {-3, 4}, {-5, 6}},
		{{-7, 8}, {-9, 10}, {-11, 12}},
	}
	if err := f.WriteVarNG[int8]("b3d", b3d); err != nil {
		t.Fatalf("WriteVarNG b3d: %v", err)
	}

	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()

	var out3d [][][]float32
	if err := f2.ReadVarNG[float32]("f3d", &out3d); err != nil {
		t.Fatalf("ReadVarNG f3d: %v", err)
	}
	if !reflect.DeepEqual(out3d, f3d) {
		t.Errorf("f3d mismatch:\ngot  %v\nwant %v", out3d, f3d)
	}

	var out2d [][]int32
	if err := f2.ReadVarNG[int32]("i2d", &out2d); err != nil {
		t.Fatalf("ReadVarNG i2d: %v", err)
	}
	if !reflect.DeepEqual(out2d, i2d) {
		t.Errorf("i2d mismatch:\ngot  %v\nwant %v", out2d, i2d)
	}

	var out1d []float64
	if err := f2.ReadVarNG[float64]("f1d", &out1d); err != nil {
		t.Fatalf("ReadVarNG f1d: %v", err)
	}
	if !reflect.DeepEqual(out1d, f1d) {
		t.Errorf("f1d mismatch:\ngot  %v\nwant %v", out1d, f1d)
	}

	var outS2d [][]int16
	if err := f2.ReadVarNG[int16]("s2d", &outS2d); err != nil {
		t.Fatalf("ReadVarNG s2d: %v", err)
	}
	if !reflect.DeepEqual(outS2d, s2d) {
		t.Errorf("s2d mismatch:\ngot  %v\nwant %v", outS2d, s2d)
	}

	var outB3d [][][]int8
	if err := f2.ReadVarNG[int8]("b3d", &outB3d); err != nil {
		t.Fatalf("ReadVarNG b3d: %v", err)
	}
	if !reflect.DeepEqual(outB3d, b3d) {
		t.Errorf("b3d mismatch:\ngot  %v\nwant %v", outB3d, b3d)
	}
}

// TestGenericMultiDimPartialRead verifies ReadAtVarNG with a
// non-zero start index on a 2D variable.
func TestGenericMultiDimPartialRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "partial.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("m", netcdf3.Float, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	want := [][]float32{
		{1, 2, 3, 4},
		{5, 6, 7, 8},
	}
	if err := f.WriteVarNG[float32]("m", want); err != nil {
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

	// Read starting at element 3 (i.e. second row, first column).
	// Element count = 8 - 3 = 5 → result has shape [2, ?] truncated.
	// The unflatten logic packs into rows of width v.Shape[1]=4, so
	// dst is shape [5/4 rounded up, ?] — actually unflattenIntoT
	// just lays them out in row-major order, so for a 2D [2,4]
	// variable reading 5 elements gives a [2,4] nested slice with
	// the first 5 cells filled (in row-major order), the rest zero.
	var out [][]float32
	if err := f2.ReadAtVarNG[float32]("m", &out, 3); err != nil {
		t.Fatal(err)
	}
	// First row: [4, 5, 6, 7] (elements 3,4,5,6).
	if !reflect.DeepEqual(out[0], []float32{4, 5, 6, 7}) {
		t.Errorf("row 0: got %v, want [4 5 6 7]", out[0])
	}
	// Second row: [8, 0, 0, 0] (element 7, then zero).
	if !reflect.DeepEqual(out[1], []float32{8, 0, 0, 0}) {
		t.Errorf("row 1: got %v, want [8 0 0 0]", out[1])
	}
}

// TestGenericMultiDimTypeMismatch verifies that WriteVarNG rejects
// slices whose leaf element type does not match the variable.
func TestGenericMultiDimTypeMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mismatch.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("y", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("x", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("f2d", netcdf3.Float, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}

	// [][]int32 into a Float variable.
	if err := f.WriteVarNG[int32]("f2d", [][]int32{{1, 2, 3}, {4, 5, 6}}); err == nil {
		t.Error("expected type mismatch")
	}
	// []string is not a supported leaf.
	if err := f.WriteVarNG[float32]("f2d", [][]string{{"a", "b", "c"}, {"d", "e", "f"}}); err == nil {
		t.Error("expected unsupported-element error")
	}
	// Rank mismatch: 1D instead of 2D.
	if err := f.WriteVarNG[float32]("f2d", []float32{1, 2, 3, 4, 5, 6}); err == nil {
		t.Error("expected rank mismatch")
	}
}

// TestGenericMultiDimChar verifies Char/Byte compatibility.
func TestGenericMultiDimChar(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "char.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("c", netcdf3.Char, []string{"n"}); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteVarNG[int8]("c", []int8{'h', 'e', 'l', 'p'}); err != nil {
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

	var got []int8
	if err := f2.ReadVarNG[int8]("c", &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []int8{'h', 'e', 'l', 'p'}) {
		t.Errorf("got %v, want [h e l p]", got)
	}
}
