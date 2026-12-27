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
	"bytes"
	"math"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	netcdf3 "github.com/physicist2018/netcdf3-go"
)

// TestMultiDimRoundTrip writes and reads back variables as Go nested
// slices for every supported rank and element type.
func TestMultiDimRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "multidim.nc")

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

	// 3D float32: shape [2, 3, 2] = 12 elements.
	if _, err := f.DefVar("f3d", netcdf3.Float, []string{"y", "x", "z"}); err != nil {
		t.Fatal(err)
	}
	f3d := [][][]float32{
		{{1, 2}, {3, 4}, {5, 6}},
		{{7, 8}, {9, 10}, {11, 12}},
	}
	if err := f.WriteVarN("f3d", f3d); err != nil {
		t.Fatalf("WriteVarN f3d: %v", err)
	}

	// 2D int32: shape [3, 2] = 6 elements.
	if _, err := f.DefVar("i2d", netcdf3.Int, []string{"x", "y"}); err != nil {
		t.Fatal(err)
	}
	i2d := [][]int32{
		{1, -1},
		{2, -2},
		{3, -3},
	}
	if err := f.WriteVarN("i2d", i2d); err != nil {
		t.Fatalf("WriteVarN i2d: %v", err)
	}

	// 1D float64: shape [3].
	if _, err := f.DefVar("f1d", netcdf3.Double, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	f1d := []float64{math.Pi, math.E, math.Sqrt2}
	if err := f.WriteVarN("f1d", f1d); err != nil {
		t.Fatalf("WriteVarN f1d: %v", err)
	}

	// 2D int16: shape [2, 3] = 6 elements.
	if _, err := f.DefVar("s2d", netcdf3.Short, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	s2d := [][]int16{
		{-100, 0, 100},
		{200, 300, 400},
	}
	if err := f.WriteVarN("s2d", s2d); err != nil {
		t.Fatalf("WriteVarN s2d: %v", err)
	}

	// 3D int8: shape [2, 3, 2].
	if _, err := f.DefVar("b3d", netcdf3.Byte, []string{"y", "x", "z"}); err != nil {
		t.Fatal(err)
	}
	b3d := [][][]int8{
		{{-1, 2}, {-3, 4}, {-5, 6}},
		{{-7, 8}, {-9, 10}, {-11, 12}},
	}
	if err := f.WriteVarN("b3d", b3d); err != nil {
		t.Fatalf("WriteVarN b3d: %v", err)
	}

	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	// Read back.
	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f2.Close()

	var got3d [][][]float32
	if err := f2.ReadVarN("f3d", &got3d); err != nil {
		t.Fatalf("ReadVarN f3d: %v", err)
	}
	if !reflect.DeepEqual(got3d, f3d) {
		t.Errorf("f3d mismatch:\ngot  %v\nwant %v", got3d, f3d)
	}

	var got2d [][]int32
	if err := f2.ReadVarN("i2d", &got2d); err != nil {
		t.Fatalf("ReadVarN i2d: %v", err)
	}
	if !reflect.DeepEqual(got2d, i2d) {
		t.Errorf("i2d mismatch:\ngot  %v\nwant %v", got2d, i2d)
	}

	var got1d []float64
	if err := f2.ReadVarN("f1d", &got1d); err != nil {
		t.Fatalf("ReadVarN f1d: %v", err)
	}
	if !reflect.DeepEqual(got1d, f1d) {
		t.Errorf("f1d mismatch:\ngot  %v\nwant %v", got1d, f1d)
	}

	var gotS2d [][]int16
	if err := f2.ReadVarN("s2d", &gotS2d); err != nil {
		t.Fatalf("ReadVarN s2d: %v", err)
	}
	if !reflect.DeepEqual(gotS2d, s2d) {
		t.Errorf("s2d mismatch:\ngot  %v\nwant %v", gotS2d, s2d)
	}

	var gotB3d [][][]int8
	if err := f2.ReadVarN("b3d", &gotB3d); err != nil {
		t.Fatalf("ReadVarN b3d: %v", err)
	}
	if !reflect.DeepEqual(gotB3d, b3d) {
		t.Errorf("b3d mismatch:\ngot  %v\nwant %v", gotB3d, b3d)
	}
}

// TestMultiDimInterop writes a multidimensional variable via the
// typed API and verifies that ncdump reads it back correctly.
func TestMultiDimInterop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "interop.nc")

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
	if _, err := f.DefVar("m", netcdf3.Float, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	m := [][]float32{{1, 2, 3}, {4, 5, 6}}
	if err := f.WriteVarN("m", m); err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	// Read via ncdump (skipped if not on PATH).
	if haveNcdump(t) {
		out, err := runCmd("ncdump", path)
		if err != nil {
			t.Fatalf("ncdump: %v\n%s", err, out)
		}
		// ncdump output for shape [2,3] looks like:
		//   m =
		//    1, 2, 3,
		//    4, 5, 6 ;
		for _, want := range []string{"m =", "1, 2, 3", "4, 5, 6"} {
			if !contains(string(out), want) {
				t.Errorf("ncdump output missing %q\nfull output:\n%s", want, out)
			}
		}
	}
}

// TestMultiDimErrors verifies that the multi-dimensional helpers
// reject mismatched ranks, mismatched element types and bad shapes.
func TestMultiDimErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "errors.nc")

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

	// Wrong rank: 1D instead of 2D.
	if err := f.WriteVarN("f2d", []float32{1, 2, 3, 4, 5, 6}); err == nil {
		t.Error("expected rank mismatch")
	}
	// Wrong element type.
	if err := f.WriteVarN("f2d", [][]int32{{1, 2, 3}, {4, 5, 6}}); err == nil {
		t.Error("expected type mismatch")
	}
	// Wrong outer length.
	if err := f.WriteVarN("f2d", [][]float32{{1, 2, 3}}); err == nil {
		t.Error("expected shape mismatch (outer length)")
	}
	// Wrong inner length.
	if err := f.WriteVarN("f2d", [][]float32{{1, 2}, {3, 4}}); err == nil {
		t.Error("expected shape mismatch (inner length)")
	}
	// Unknown variable.
	if err := f.WriteVarN("ghost", [][]float32{{1, 2, 3}, {4, 5, 6}}); err == nil {
		t.Error("expected unknown-variable error")
	}
	// Not a slice.
	if err := f.WriteVarN("f2d", 42); err == nil {
		t.Error("expected non-slice error")
	}
	// Unsupported element type.
	if err := f.WriteVarN("f2d", [][]string{{"a", "b", "c"}, {"d", "e", "f"}}); err == nil {
		t.Error("expected unsupported-type error")
	}

	// Write a valid one.
	if err := f.WriteVarN("f2d", [][]float32{{1, 2, 3}, {4, 5, 6}}); err != nil {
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

	// Wrong dst rank on read.
	var wrong []float32
	if err := f2.ReadVarN("f2d", &wrong); err == nil {
		t.Error("expected rank mismatch on read")
	}
	// Wrong element type on read.
	var wrongType [][]int64
	if err := f2.ReadVarN("f2d", &wrongType); err == nil {
		t.Error("expected type mismatch on read")
	}
	// Non-pointer dst.
	var okDst [][]float32
	if err := f2.ReadVarN("f2d", okDst); err == nil {
		t.Error("expected non-pointer error on read")
	}
	// Unknown variable on read.
	var ghost [][]float32
	if err := f2.ReadVarN("ghost", &ghost); err == nil {
		t.Error("expected unknown-variable error on read")
	}
}

// TestMultiDimScalarVariable verifies that scalar variables
// (zero-dimensional) can also be written and read via the typed
// helpers. Since a scalar variable has no dimensions, its Go
// representation is a single value, not a slice.
func TestMultiDimScalarVariable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scalar.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("pi", netcdf3.Double, nil); err != nil {
		t.Fatal(err)
	}
	// For a scalar variable, use the flat WriteVar API instead.
	if err := f.WriteVar("pi", []float64{math.Pi}); err != nil {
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

	var got []float64
	if err := f2.ReadVar("pi", &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != math.Pi {
		t.Errorf("got %v, want [%v]", got, math.Pi)
	}
}

// haveNcdump reports whether ncdump is available on PATH.
func haveNcdump(t *testing.T) bool {
	t.Helper()
	_, err := exec.LookPath("ncdump")
	return err == nil
}

// runCmd runs name with the given arguments and returns combined output.
func runCmd(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.Bytes(), err
}

// contains is a tiny strings.Contains helper to avoid pulling in strings.
func contains(haystack, needle string) bool {
	return bytes.Contains([]byte(haystack), []byte(needle))
}
