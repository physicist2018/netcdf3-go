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

// TestGenericRoundTrip exercises the new generic WriteVarG / ReadVarG
// helpers for every supported element type.
func TestGenericRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "generic.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 4); err != nil {
		t.Fatal(err)
	}

	type tc struct {
		name, varName string
		ncType        netcdf3.Type
		in, want      any
	}
	cases := []tc{
		{"int8", "i8", netcdf3.Byte, []int8{-1, -2, -3, -4}, []int8{-1, -2, -3, -4}},
		{"int16", "i16", netcdf3.Short, []int16{1000, -2000, 3000, -4000}, []int16{1000, -2000, 3000, -4000}},
		{"int32", "i32", netcdf3.Int, []int32{1 << 20, -(1 << 21), 1 << 22, -(1 << 23)}, []int32{1 << 20, -(1 << 21), 1 << 22, -(1 << 23)}},
		{"float32", "f32", netcdf3.Float, []float32{1.5, -2.5, 3.5, -4.5}, []float32{1.5, -2.5, 3.5, -4.5}},
		{"float64", "f64", netcdf3.Double, []float64{math.Pi, math.E, math.Sqrt2, 0}, []float64{math.Pi, math.E, math.Sqrt2, 0}},
	}
	for _, c := range cases {
		if _, err := f.DefVar(c.varName, c.ncType, []string{"n"}); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			switch in := c.in.(type) {
			case []int8:
				if err := f.WriteVarG(c.varName, in); err != nil {
					t.Fatalf("WriteVarG %s: %v", c.varName, err)
				}
			case []int16:
				if err := f.WriteVarG(c.varName, in); err != nil {
					t.Fatalf("WriteVarG %s: %v", c.varName, err)
				}
			case []int32:
				if err := f.WriteVarG(c.varName, in); err != nil {
					t.Fatalf("WriteVarG %s: %v", c.varName, err)
				}
			case []float32:
				if err := f.WriteVarG(c.varName, in); err != nil {
					t.Fatalf("WriteVarG %s: %v", c.varName, err)
				}
			case []float64:
				if err := f.WriteVarG(c.varName, in); err != nil {
					t.Fatalf("WriteVarG %s: %v", c.varName, err)
				}
			}
		})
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

	for _, c := range cases {
		t.Run("read/"+c.name, func(t *testing.T) {
			switch want := c.want.(type) {
			case []int8:
				var got []int8
				if err := f2.ReadVarG(c.varName, &got); err != nil {
					t.Fatalf("ReadVarG %s: %v", c.varName, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %v, want %v", c.varName, got, want)
				}
			case []int16:
				var got []int16
				if err := f2.ReadVarG(c.varName, &got); err != nil {
					t.Fatalf("ReadVarG %s: %v", c.varName, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %v, want %v", c.varName, got, want)
				}
			case []int32:
				var got []int32
				if err := f2.ReadVarG(c.varName, &got); err != nil {
					t.Fatalf("ReadVarG %s: %v", c.varName, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %v, want %v", c.varName, got, want)
				}
			case []float32:
				var got []float32
				if err := f2.ReadVarG(c.varName, &got); err != nil {
					t.Fatalf("ReadVarG %s: %v", c.varName, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %v, want %v", c.varName, got, want)
				}
			case []float64:
				var got []float64
				if err := f2.ReadVarG(c.varName, &got); err != nil {
					t.Fatalf("ReadVarG %s: %v", c.varName, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s: got %v, want %v", c.varName, got, want)
				}
			}
		})
	}
}

// TestGenericTypeMismatch verifies that WriteVarG rejects slices
// whose element type does not match the variable's declared NetCDF
// type. Because T is checked at runtime against v.Type, this surfaces
// as ErrTypeMismatch (not a compile error, since the type parameter
// is inferred from the slice argument).
func TestGenericTypeMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mismatch.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("t", netcdf3.Float, []string{"n"}); err != nil {
		t.Fatal(err)
	}

	// int32 slice into a Float variable → runtime type mismatch.
	if err := f.WriteVarG("t", []int32{1, 2, 3}); err == nil {
		t.Error("expected type mismatch on write")
	}
}

// TestGenericReadAtVarG exercises the partial-read counterpart.
func TestGenericReadAtVarG(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "readat.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 5); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("v", netcdf3.Int, []string{"n"}); err != nil {
		t.Fatal(err)
	}
	want := []int32{10, 20, 30, 40, 50}
	if err := f.WriteVarG("v", want); err != nil {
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

	// Read 4 elements starting at index 1 → [20, 30, 40, 50].
	dst := make([]int32, 4)
	if err := f2.ReadAtVarG("v", &dst, 1); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dst, []int32{20, 30, 40, 50}) {
		t.Errorf("got %v, want [20 30 40 50]", dst)
	}
}

// TestGenericCharVsByte verifies that a Char variable accepts an
// []int8 slice via the generic API (just like the existing WriteVar).
func TestGenericCharVsByte(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "char.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("c", netcdf3.Char, []string{"n"}); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteVarG("c", []int8{'h', 'i', '!'}); err != nil {
		t.Fatalf("WriteVarG Char: %v", err)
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
	if err := f2.ReadVarG("c", &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []int8{'h', 'i', '!'}) {
		t.Errorf("got %v, want [h i !]", got)
	}
}
