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
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	netcdf3 "github.com/physicist2018/netcdf3-go"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := f.DefDim("time", 4); err != nil {
		t.Fatalf("DefDim time: %v", err)
	}
	if _, err := f.DefDim("level", 3); err != nil {
		t.Fatalf("DefDim level: %v", err)
	}
	if _, err := f.DefDim("lat", 2); err != nil {
		t.Fatalf("DefDim lat: %v", err)
	}
	if _, err := f.DefDim("lon", 2); err != nil {
		t.Fatalf("DefDim lon: %v", err)
	}

	if err := f.PutAttr("title", netcdf3.Char, "demo file"); err != nil {
		t.Fatalf("PutAttr title: %v", err)
	}
	if err := f.PutAttr("fill_value", netcdf3.Float, float32(-999.0)); err != nil {
		t.Fatalf("PutAttr fill_value: %v", err)
	}

	temp, err := f.DefVar("temperature", netcdf3.Float, []string{"time", "level", "lat", "lon"})
	if err != nil {
		t.Fatalf("DefVar temperature: %v", err)
	}
	if err := f.PutVarAttr("temperature", "units", netcdf3.Char, "K"); err != nil {
		t.Fatalf("PutVarAttr units: %v", err)
	}

	// Build expected values.
	want := make([]float32, temp.Size())
	for i := range want {
		want[i] = float32(i) * 0.5
	}
	if err := f.WriteVarData("temperature", float32Bytes(want)); err != nil {
		t.Fatalf("WriteVarData: %v", err)
	}

	if err := f.Write(); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Re-open and read back.
	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f2.Close()

	title, ok := f2.Attr("title")
	if !ok {
		t.Fatal("global attr 'title' not found")
	}
	if s, ok := title.AttrString(); !ok || s != "demo file" {
		t.Errorf("title = %q, want %q (ok=%v)", s, "demo file", ok)
	}
	fv, ok := f2.Attr("fill_value")
	if !ok {
		t.Fatal("global attr 'fill_value' not found")
	}
	if v, ok := fv.Value.([]float32); !ok || len(v) != 1 || v[0] != -999.0 {
		t.Errorf("fill_value = %v, want -999.0", fv.Value)
	}

	v, ok := f2.Var("temperature")
	if !ok {
		t.Fatal("var 'temperature' not found")
	}
	if got, want := v.Size(), 4*3*2*2; got != want {
		t.Errorf("Size = %d, want %d", got, want)
	}
	if got, want := v.Bytes(), 4*3*2*2*4; got != want {
		t.Errorf("Bytes = %d, want %d", got, want)
	}
	units, ok := v.Attrs["units"]
	if !ok {
		t.Fatal("var attr 'units' not found")
	}
	if s, ok := units.AttrString(); !ok || s != "K" {
		t.Errorf("units = %q, want %q (ok=%v)", s, "K", ok)
	}

	got := make([]float32, v.Size())
	if err := f2.Read(v, &got); err != nil {
		t.Fatalf("Read: %v", err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %v, want %v", i, got[i], want[i])
			break
		}
	}
}

func TestTypes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "types.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	f.DefDim("n", 4)

	// byte
	_, _ = f.DefVar("by", netcdf3.Byte, []string{"n"})
	bdata := []int8{-1, 0, 1, 127}
	f.WriteVarData("by", int8Bytes(bdata))

	// short
	_, _ = f.DefVar("sh", netcdf3.Short, []string{"n"})
	sdata := []int16{-1000, 0, 1000, 32767}
	f.WriteVarData("sh", int16Bytes(sdata))

	// int
	_, _ = f.DefVar("it", netcdf3.Int, []string{"n"})
	idata := []int32{-1, 0, 1, 1 << 30}
	f.WriteVarData("it", int32Bytes(idata))

	// double
	_, _ = f.DefVar("du", netcdf3.Double, []string{"n"})
	ddata := []float64{-math.MaxFloat64, 0, 1.5, math.Pi}
	f.WriteVarData("du", float64Bytes(ddata))

	if err := f.Write(); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f2.Close()

	checkBytes(t, f2, "by", bdata)
	checkShorts(t, f2, "sh", sdata)
	checkInts(t, f2, "it", idata)
	checkFloats(t, f2, "du", ddata)
}

func TestScalars(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scalar.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := f.DefVar("pi", netcdf3.Double, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteVarData("pi", float64Bytes([]float64{math.Pi})); err != nil {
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
	v, ok := f2.Var("pi")
	if !ok {
		t.Fatal("var pi not found")
	}
	if v.Size() != 1 {
		t.Errorf("Size = %d, want 1", v.Size())
	}
	got := make([]float64, 1)
	if err := f2.Read(v, &got); err != nil {
		t.Fatal(err)
	}
	if got[0] != math.Pi {
		t.Errorf("got %v, want %v", got[0], math.Pi)
	}
}

// TestTypedRoundTrip exercises the high-level WriteVar / ReadVar API
// for every supported element type, including multi-dimensional
// variables.
func TestTypedRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "typed.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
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

	// 3-D int8 variable.
	if _, err := f.DefVar("i8", netcdf3.Byte, []string{"y", "x", "z"}); err != nil {
		t.Fatal(err)
	}
	i8want := []int8{-1, 2, -3, 4, -5, 6, -7, 8, -9, 10, -11, 12}
	if err := f.WriteVar("i8", i8want); err != nil {
		t.Fatalf("WriteVar i8: %v", err)
	}

	// 2-D int16 variable.
	if _, err := f.DefVar("i16", netcdf3.Short, []string{"y", "x"}); err != nil {
		t.Fatal(err)
	}
	i16want := []int16{-1000, 0, 1000, 2000, -2000, 30000}
	if err := f.WriteVar("i16", i16want); err != nil {
		t.Fatalf("WriteVar i16: %v", err)
	}

	// 2-D int32 variable.
	if _, err := f.DefVar("i32", netcdf3.Int, []string{"x", "y"}); err != nil {
		t.Fatal(err)
	}
	i32want := []int32{-1 << 30, 0, 1 << 30, 42, -42, 1000000}
	if err := f.WriteVar("i32", i32want); err != nil {
		t.Fatalf("WriteVar i32: %v", err)
	}

	// 3-D float32 variable.
	if _, err := f.DefVar("f32", netcdf3.Float, []string{"z", "y", "x"}); err != nil {
		t.Fatal(err)
	}
	f32want := []float32{1.5, -2.5, 3.5, -4.5, 5.5, -6.5, 7.5, -8.5, 9.5, -10.5, 11.5, -12.5}
	if err := f.WriteVar("f32", f32want); err != nil {
		t.Fatalf("WriteVar f32: %v", err)
	}

	// 1-D float64 variable.
	if _, err := f.DefVar("f64", netcdf3.Double, []string{"x"}); err != nil {
		t.Fatal(err)
	}
	f64want := []float64{math.Pi, math.E, math.Sqrt2}
	if err := f.WriteVar("f64", f64want); err != nil {
		t.Fatalf("WriteVar f64: %v", err)
	}

	if err := f.Write(); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Re-open and read back via ReadVar with auto-allocated slices.
	f2, err := netcdf3.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f2.Close()

	var i8got []int8
	if err := f2.ReadVar("i8", &i8got); err != nil {
		t.Fatalf("ReadVar i8: %v", err)
	}
	if !equalInt8(i8got, i8want) {
		t.Errorf("i8 mismatch: got %v want %v", i8got, i8want)
	}

	var i16got []int16
	if err := f2.ReadVar("i16", &i16got); err != nil {
		t.Fatalf("ReadVar i16: %v", err)
	}
	if !equalInt16(i16got, i16want) {
		t.Errorf("i16 mismatch: got %v want %v", i16got, i16want)
	}

	var i32got []int32
	if err := f2.ReadVar("i32", &i32got); err != nil {
		t.Fatalf("ReadVar i32: %v", err)
	}
	if !equalInt32(i32got, i32want) {
		t.Errorf("i32 mismatch: got %v want %v", i32got, i32want)
	}

	var f32got []float32
	if err := f2.ReadVar("f32", &f32got); err != nil {
		t.Fatalf("ReadVar f32: %v", err)
	}
	if !equalFloat32(f32got, f32want) {
		t.Errorf("f32 mismatch: got %v want %v", f32got, f32want)
	}

	var f64got []float64
	if err := f2.ReadVar("f64", &f64got); err != nil {
		t.Fatalf("ReadVar f64: %v", err)
	}
	if !equalFloat64(f64got, f64want) {
		t.Errorf("f64 mismatch: got %v want %v", f64got, f64want)
	}

	// Verify shape metadata is exposed as advertised.
	for _, tc := range []struct {
		name  string
		shape []int
	}{
		{"i8", []int{2, 3, 2}},
		{"i16", []int{2, 3}},
		{"i32", []int{3, 2}},
		{"f32", []int{2, 2, 3}},
		{"f64", []int{3}},
	} {
		v, ok := f2.Var(tc.name)
		if !ok {
			t.Fatalf("var %s not found", tc.name)
		}
		if len(v.Shape) != len(tc.shape) {
			t.Errorf("%s: rank=%d, want %d", tc.name, len(v.Shape), len(tc.shape))
			continue
		}
		for i := range tc.shape {
			if v.Shape[i] != tc.shape[i] {
				t.Errorf("%s: shape[%d]=%d, want %d", tc.name, i, v.Shape[i], tc.shape[i])
			}
		}
	}
}

// TestTypedReadAt exercises ReadAtVar with a partial read.
func TestTypedReadAt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "readat.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 8); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("v", netcdf3.Float, []string{"n"}); err != nil {
		t.Fatal(err)
	}
	want := []float32{1, 2, 3, 4, 5, 6, 7, 8}
	if err := f.WriteVar("v", want); err != nil {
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

	// Read middle four elements.
	var got []float32
	if err := f2.ReadAtVar("v", &got, 2); err != nil {
		t.Fatalf("ReadAtVar: %v", err)
	}
	if len(got) != 6 {
		t.Fatalf("got %d elements, want 6", len(got))
	}
	for i, x := range []float32{3, 4, 5, 6, 7, 8} {
		if got[i] != x {
			t.Errorf("got[%d] = %v, want %v", i, got[i], x)
		}
	}

	// Pre-sized slice should also work.
	dst := make([]float32, 3)
	if err := f2.ReadAtVar("v", &dst, 5); err != nil {
		t.Fatalf("ReadAtVar pre-sized: %v", err)
	}
	if !equalFloat32(dst, []float32{6, 7, 8}) {
		t.Errorf("got %v, want [6 7 8]", dst)
	}
}

// TestTypedErrors verifies that the typed helpers reject the most
// common misuse patterns.
func TestTypedErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "errors.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("n", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("f", netcdf3.Float, []string{"n"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefVar("i", netcdf3.Int, []string{"n"}); err != nil {
		t.Fatal(err)
	}

	// Wrong length.
	if err := f.WriteVar("f", []float32{1, 2, 3}); err == nil {
		t.Error("expected length mismatch")
	}
	// Wrong type.
	if err := f.WriteVar("f", []int32{1, 2, 3, 4}); err == nil {
		t.Error("expected type mismatch")
	}
	// Unknown variable.
	if err := f.WriteVar("ghost", []float32{1, 2, 3, 4}); err == nil {
		t.Error("expected unknown-variable error")
	}
	// Unsupported slice type.
	if err := f.WriteVar("f", []string{"a", "b", "c", "d"}); err == nil {
		t.Error("expected unsupported-type error")
	}

	if err := f.WriteVar("f", []float32{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteVar("i", []int32{10, 20, 30, 40}); err != nil {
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

	// Bad dst pointer shape.
	var bad []float64
	if err := f2.ReadVar("f", &bad); err == nil {
		t.Error("expected type mismatch on read")
	}
	// Pre-sized slice with wrong length.
	wrong := make([]float32, 2)
	if err := f2.ReadVar("f", &wrong); err == nil {
		t.Error("expected shape mismatch on read")
	}
	// Start out of range.
	var tail []float32
	if err := f2.ReadAtVar("f", &tail, 5); err == nil {
		t.Error("expected start-out-of-range error")
	}
	// Unknown var.
	var x []float32
	if err := f2.ReadVar("ghost", &x); err == nil {
		t.Error("expected unknown-variable error on read")
	}
}

func equalInt8(a, b []int8) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalInt16(a, b []int16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalInt32(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalFloat32(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalFloat64(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// --- helpers ---

// testByteOrder is the on-disk byte order used by the writer. It must match
// the writer's choice so that round-trip tests work regardless of the
// host endianness. Classic files use big-endian by default.
var testByteOrder = binary.BigEndian

func float32Bytes(s []float32) []byte {
	buf := bytes.NewBuffer(nil)
	for _, v := range s {
		_ = binary.Write(buf, testByteOrder, v)
	}
	return buf.Bytes()
}

func float64Bytes(s []float64) []byte {
	buf := bytes.NewBuffer(nil)
	for _, v := range s {
		_ = binary.Write(buf, testByteOrder, v)
	}
	return buf.Bytes()
}

func int8Bytes(s []int8) []byte {
	out := make([]byte, len(s))
	for i, v := range s {
		out[i] = byte(v)
	}
	return out
}

func int16Bytes(s []int16) []byte {
	buf := bytes.NewBuffer(nil)
	for _, v := range s {
		_ = binary.Write(buf, testByteOrder, uint16(v))
	}
	return buf.Bytes()
}

func int32Bytes(s []int32) []byte {
	buf := bytes.NewBuffer(nil)
	for _, v := range s {
		_ = binary.Write(buf, testByteOrder, uint32(v))
	}
	return buf.Bytes()
}

func checkBytes(t *testing.T, f *netcdf3.File, name string, want []int8) {
	t.Helper()
	v, _ := f.Var(name)
	got := make([]int8, v.Size())
	if err := f.Read(v, &got); err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

func checkShorts(t *testing.T, f *netcdf3.File, name string, want []int16) {
	t.Helper()
	v, _ := f.Var(name)
	got := make([]int16, v.Size())
	if err := f.Read(v, &got); err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

func checkInts(t *testing.T, f *netcdf3.File, name string, want []int32) {
	t.Helper()
	v, _ := f.Var(name)
	got := make([]int32, v.Size())
	if err := f.Read(v, &got); err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

func checkFloats(t *testing.T, f *netcdf3.File, name string, want []float64) {
	t.Helper()
	v, _ := f.Var(name)
	got := make([]float64, v.Size())
	if err := f.Read(v, &got); err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %v, want %v", name, i, got[i], want[i])
		}
	}
}

// TestNcgenInterop generates a Classic-format file with ncgen and then
// reads it back through the package, verifying that dims/attrs/vars and
// data round-trip correctly between reference tools and our reader.
func TestNcgenInterop(t *testing.T) {
	if _, err := exec.LookPath("ncgen"); err != nil {
		t.Skip("ncgen not on PATH")
	}
	dir := t.TempDir()
	cdl := filepath.Join(dir, "demo.cdl")
	nc := filepath.Join(dir, "demo.nc")
	cdlSrc := `netcdf demo {
dimensions:
	time = 4 ;
	level = 3 ;
variables:
	float temperature(time, level) ;
		temperature:units = "K" ;
data:
 temperature =
  0, 0.5, 1,
  1.5, 2, 2.5,
  3, 3.5, 4,
  4.5, 5, 5.5 ;
}
`
	if err := writeFile(cdl, []byte(cdlSrc)); err != nil {
		t.Fatalf("write cdl: %v", err)
	}
	cmd := exec.Command("ncgen", "-k1", "-o", nc, cdl)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ncgen: %v\n%s", err, out)
	}

	f, err := netcdf3.Open(nc)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()

	if got := f.Format(); got != "NetCDF-3 Classic" {
		t.Errorf("Format = %q, want %q", got, "NetCDF-3 Classic")
	}
	time, ok := f.Dim("time")
	if !ok || time.Len != 4 {
		t.Errorf("time dim = %v, want len 4", time)
	}
	level, ok := f.Dim("level")
	if !ok || level.Len != 3 {
		t.Errorf("level dim = %v, want len 3", level)
	}
	v, ok := f.Var("temperature")
	if !ok {
		t.Fatal("variable temperature not found")
	}
	if v.Type != netcdf3.Float {
		t.Errorf("temperature type = %v, want Float", v.Type)
	}
	if got := v.Size(); got != 12 {
		t.Errorf("temperature Size = %d, want 12", got)
	}
	units, ok := v.Attrs["units"]
	if !ok {
		t.Fatal("units attr not found")
	}
	if s, ok := units.AttrString(); !ok || s != "K" {
		t.Errorf("units = %q, want %q (ok=%v)", s, "K", ok)
	}
	want := []float32{0, 0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5, 5.5}
	got := make([]float32, v.Size())
	if err := f.Read(v, &got); err != nil {
		t.Fatalf("Read: %v", err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

// TestNcDumpInterop writes a file with the package and runs ncdump on
// it. If ncdump can read the file (exit 0 and header in stdout), our
// writer is compatible with the reference tool.
func TestNcDumpInterop(t *testing.T) {
	if _, err := exec.LookPath("ncdump"); err != nil {
		t.Skip("ncdump not on PATH")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.nc")

	f, err := netcdf3.Create(path)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := f.DefDim("time", 4); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DefDim("level", 3); err != nil {
		t.Fatal(err)
	}
	v, err := f.DefVar("temperature", netcdf3.Float, []string{"time", "level"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.PutVarAttr("temperature", "units", netcdf3.Char, "K"); err != nil {
		t.Fatal(err)
	}
	data := make([]float32, v.Size())
	for i := range data {
		data[i] = float32(i) * 0.5
	}
	if err := f.WriteVarData("temperature", float32Bytes(data)); err != nil {
		t.Fatal(err)
	}
	if err := f.Write(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("ncdump", "-h", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ncdump -h: %v\noutput:\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("float temperature(time, level)")) {
		t.Errorf("ncdump output missing variable line; got:\n%s", out)
	}

	out, err = exec.Command("ncdump", "-k", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ncdump -k: %v\noutput:\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("classic")) {
		t.Errorf("ncdump -k did not report classic; got:\n%s", out)
	}
}

func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o644)
}
