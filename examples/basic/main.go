// Basic write/read example for netcdf3-go.
package main

import (
	"encoding/binary"
	"log"
	"math"

	netcdf3 "github.com/physicist2018/netcdf3-go"
)

func main() {
	path := "/tmp/example.nc"
	if err := write(path); err != nil {
		log.Fatalf("write: %v", err)
	}
	if err := read(path); err != nil {
		log.Fatalf("read: %v", err)
	}
	if err := read("/tmp/ref.nc"); err != nil {
		log.Fatalf("read ref: %v", err)
	}
}

func write(path string) error {
	f, err := netcdf3.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.DefDim("time", 4); err != nil {
		return err
	}
	if _, err := f.DefDim("level", 3); err != nil {
		return err
	}

	if err := f.PutAttr("title", netcdf3.Char, "demo file"); err != nil {
		return err
	}

	v, err := f.DefVar("temperature", netcdf3.Float, []string{"time", "level"})
	if err != nil {
		return err
	}
	if err := f.PutVarAttr("temperature", "units", netcdf3.Char, "K"); err != nil {
		return err
	}

	data := make([]float32, v.Size())
	for i := range data {
		data[i] = float32(i) * 0.5
	}
	if err := f.WriteVarData("temperature", float32Bytes(data)); err != nil {
		return err
	}
	return f.Write()
}

func read(path string) error {
	f, err := netcdf3.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	title, ok := f.Attr("title")
	if ok {
		if s, ok := title.AttrString(); ok {
			log.Printf("[%s] title = %q", path, s)
		}
	}

	v, ok := f.Var("temperature")
	if !ok {
		return nil
	}
	got := make([]float32, v.Size())
	if err := f.Read(v, &got); err != nil {
		return err
	}
	log.Printf("[%s] temperature = %v", path, got)
	return nil
}

func float32Bytes(s []float32) []byte {
	buf := make([]byte, 4*len(s))
	for i, v := range s {
		binary.BigEndian.PutUint32(buf[4*i:4*i+4], math.Float32bits(v))
	}
	return buf
}
