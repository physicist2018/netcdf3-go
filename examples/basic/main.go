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
