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
