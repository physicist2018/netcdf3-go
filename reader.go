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

package netcdf3

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"unsafe"
)

// peekReader lets us "unread" the most recent tag+size so that
// peek+consume patterns in the header parser stay simple.
type peekReader struct {
	r   io.Reader
	bo  binary.ByteOrder
	pos int64

	buf [8]byte
	has bool
}

func newPeekReader(r io.Reader, bo binary.ByteOrder) *peekReader {
	return &peekReader{r: r, bo: bo}
}

func (p *peekReader) readTag() (tag int32, size int32, err error) {
	if p.has {
		p.has = false
		return int32(p.bo.Uint32(p.buf[0:4])), int32(p.bo.Uint32(p.buf[4:8])), nil
	}
	var buf [8]byte
	if _, err := io.ReadFull(p.r, buf[:]); err != nil {
		return 0, 0, isUnexpectedEOF(err)
	}
	p.pos += 8
	return int32(p.bo.Uint32(buf[0:4])), int32(p.bo.Uint32(buf[4:8])), nil
}

func (p *peekReader) unread(tag, size int32) {
	p.bo.PutUint32(p.buf[0:4], uint32(tag))
	p.bo.PutUint32(p.buf[4:8], uint32(size))
	p.has = true
}

func (p *peekReader) readRaw(size int) ([]byte, error) {
	if size == 0 {
		return nil, nil
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(p.r, buf); err != nil {
		return nil, isUnexpectedEOF(err)
	}
	p.pos += int64(size)
	return buf, nil
}

// skipRaw advances past exactly size bytes (no padding).
func (p *peekReader) skipRaw(size int) error {
	if size < 0 {
		return wrap(ErrBadTag, "negative size in header", nil)
	}
	if size == 0 {
		return nil
	}
	if _, err := io.CopyN(io.Discard, p.r, int64(size)); err != nil {
		return isUnexpectedEOF(err)
	}
	p.pos += int64(size)
	return nil
}

// readUint32 reads a single uint32 from the stream.
func (p *peekReader) readUint32() (uint32, error) {
	var buf [4]byte
	if _, err := io.ReadFull(p.r, buf[:]); err != nil {
		return 0, isUnexpectedEOF(err)
	}
	p.pos += 4
	return p.bo.Uint32(buf[:]), nil
}

// readHeader reads the entire header (after the 8-byte prefix) and
// returns the dimensions, variables and global attributes.
func readHeader(r io.Reader, bo binary.ByteOrder) (dims []*Dimension, vars []*Variable, gattr map[string]*Attribute, err error) {
	p := newPeekReader(r, bo)
	attrList := map[string]*Attribute{}

	// 1) Dimension array.
	dimMap := map[string]*Dimension{}
	ordered := []string{}
	{
		tag, n, err := p.readArrayHeader()
		if err != nil {
			return nil, nil, nil, err
		}
		if tag != tagDim && tag != tagAbsent {
			return nil, nil, nil, wrap(ErrBadTag, fmt.Sprintf("expected dim array, got %#x", tag), nil)
		}
		if n < 0 {
			return nil, nil, nil, wrap(ErrDimension, "negative dim count", nil)
		}
		for i := int32(0); i < n; i++ {
			name, dimLen, err := readDim(p)
			if err != nil {
				return nil, nil, nil, err
			}
			if _, exists := dimMap[name]; exists {
				return nil, nil, nil, wrap(ErrDuplicateName, fmt.Sprintf("dimension %q", name), nil)
			}
			dimMap[name] = &Dimension{Name: name, Len: int(dimLen)}
			ordered = append(ordered, name)
		}
	}

	// 2) Global attribute array.
	{
		tag, n, err := p.readArrayHeader()
		if err != nil {
			return nil, nil, nil, err
		}
		if tag != tagAttr && tag != tagAbsent {
			return nil, nil, nil, wrap(ErrAttribute, fmt.Sprintf("expected attr array, got %#x", tag), nil)
		}
		if n < 0 {
			return nil, nil, nil, wrap(ErrAttribute, "negative attr count", nil)
		}
		for i := int32(0); i < n; i++ {
			a, err := readAttrEntry(p)
			if err != nil {
				return nil, nil, nil, err
			}
			if _, exists := attrList[a.Name]; exists {
				return nil, nil, nil, wrap(ErrDuplicateName, fmt.Sprintf("attribute %q", a.Name), nil)
			}
			attrList[a.Name] = a
		}
	}

	// 3) Variable array.
	vars = []*Variable{}
	{
		tag, n, err := p.readArrayHeader()
		if err != nil {
			return nil, nil, nil, err
		}
		if tag != tagVar && tag != tagAbsent {
			return nil, nil, nil, wrap(ErrVariable, fmt.Sprintf("expected var array, got %#x", tag), nil)
		}
		if n < 0 {
			return nil, nil, nil, wrap(ErrVariable, "negative var count", nil)
		}
		for i := int32(0); i < n; i++ {
			v, err := readVarEntry(p, ordered, dimMap)
			if err != nil {
				return nil, nil, nil, err
			}
			vars = append(vars, v)
		}
	}

	return dimSliceFromOrder(ordered, dimMap), vars, attrList, nil
}

func dimSliceFromOrder(ordered []string, dimMap map[string]*Dimension) []*Dimension {
	out := make([]*Dimension, 0, len(ordered))
	for _, n := range ordered {
		out = append(out, dimMap[n])
	}
	return out
}

// readArrayHeader reads a (tag, count) pair.
func (p *peekReader) readArrayHeader() (int32, int32, error) {
	tag, count, err := p.readTag()
	if err != nil {
		return 0, 0, err
	}
	return tag, count, nil
}

// readDim parses one NC_DIMENSION entry from the stream:
//
//	name_len | name + padding | dim_size
func readDim(p *peekReader) (name string, size int32, err error) {
	nameLen, err := p.readUint32()
	if err != nil {
		return "", 0, err
	}
	body, err := p.readRaw(int(nameLen))
	if err != nil {
		return "", 0, err
	}
	name, err = decodeName(body)
	if err != nil {
		return "", 0, err
	}
	if err := p.skipRaw(pad4(int(nameLen))); err != nil {
		return "", 0, err
	}
	dimLen, err := p.readUint32()
	if err != nil {
		return "", 0, err
	}
	return name, int32(dimLen), nil
}

// readAttrArray reads an (NC_ATTRIBUTE | count | attrs...) block,
// used both for global attributes and per-variable attributes.
// Returns an empty map for the NC_UNSPECIFIED/absent form.
func readAttrArray(p *peekReader) (map[string]*Attribute, error) {
	tag, n, err := p.readArrayHeader()
	if err != nil {
		return nil, err
	}
	if tag != tagAttr && tag != tagAbsent {
		return nil, wrap(ErrAttribute, fmt.Sprintf("expected attr array, got %#x", tag), nil)
	}
	out := map[string]*Attribute{}
	if tag == tagAbsent {
		return out, nil
	}
	for i := int32(0); i < n; i++ {
		a, err := readAttrEntry(p)
		if err != nil {
			return nil, err
		}
		out[a.Name] = a
	}
	return out, nil
}

// readAttrEntry parses one NC_ATTRIBUTE entry from the stream:
//
//	name_len | name + padding | nc_type | nelems | data + padding
func readAttrEntry(p *peekReader) (*Attribute, error) {
	nameLen, err := p.readUint32()
	if err != nil {
		return nil, err
	}
	body, err := p.readRaw(int(nameLen))
	if err != nil {
		return nil, err
	}
	name, err := decodeName(body)
	if err != nil {
		return nil, err
	}
	if err := p.skipRaw(pad4(int(nameLen))); err != nil {
		return nil, err
	}
	var hdr [8]byte
	if _, err := io.ReadFull(p.r, hdr[:]); err != nil {
		return nil, isUnexpectedEOF(err)
	}
	p.pos += 8
	ncType := Type(p.bo.Uint32(hdr[0:4]))
	nelems := int(p.bo.Uint32(hdr[4:8]))
	if !validType(ncType) {
		return nil, wrap(ErrUnsupported, fmt.Sprintf("attribute %q has unknown type %v", name, ncType), nil)
	}
	ts := ncType.Size()
	dataLen := nelems * ts
	data, err := p.readRaw(dataLen)
	if err != nil {
		return nil, err
	}
	if err := p.skipRaw(pad4(dataLen)); err != nil {
		return nil, err
	}
	val, err := decodeAttribute(ncType, data, nelems, p.bo)
	if err != nil {
		return nil, err
	}
	return &Attribute{Name: name, Type: ncType, Value: val}, nil
}

// readVarEntry parses one NC_VARIABLE entry from the stream:
//
//	name_len | name + padding | ndims | dimids | (local attr array)
//	| nc_type | vsize | offset
func readVarEntry(p *peekReader, ordered []string, dimMap map[string]*Dimension) (*Variable, error) {
	nameLen, err := p.readUint32()
	if err != nil {
		return nil, err
	}
	nameBody, err := p.readRaw(int(nameLen))
	if err != nil {
		return nil, err
	}
	name, err := decodeName(nameBody)
	if err != nil {
		return nil, err
	}
	if err := p.skipRaw(pad4(int(nameLen))); err != nil {
		return nil, err
	}
	ndimsU, err := p.readUint32()
	if err != nil {
		return nil, err
	}
	ndims := int(ndimsU)
	if ndims < 0 {
		return nil, wrap(ErrVariable, fmt.Sprintf("%q: negative ndims %d", name, ndims), nil)
	}
	dimNames := make([]string, ndims)
	shape := make([]int, ndims)
	for i := 0; i < ndims; i++ {
		idU, err := p.readUint32()
		if err != nil {
			return nil, err
		}
		id := int(idU)
		if id < 0 || id >= len(ordered) {
			return nil, wrap(ErrVariable, fmt.Sprintf("%q: unknown dim id %d", name, id), nil)
		}
		dimNames[i] = ordered[id]
		shape[i] = dimMap[ordered[id]].Len
	}
	attrs, err := readAttrArray(p)
	if err != nil {
		return nil, err
	}
	var tail [12]byte
	if _, err := io.ReadFull(p.r, tail[:]); err != nil {
		return nil, isUnexpectedEOF(err)
	}
	p.pos += 12
	vType := Type(p.bo.Uint32(tail[0:4]))
	vsize := int64(p.bo.Uint32(tail[4:8]))
	offset := int64(p.bo.Uint32(tail[8:12]))
	if !validType(vType) {
		return nil, wrap(ErrUnsupported, fmt.Sprintf("variable %q has unknown type %v", name, vType), nil)
	}
	// vsize is informational (redundant in Classic); not strictly checked.
	_ = vsize
	return &Variable{
		Name:    name,
		Type:    vType,
		Dims:    dimNames,
		Shape:   shape,
		Attrs:   attrs,
		_offset: offset,
	}, nil
}

// decodeName extracts a name from its raw bytes (no NUL terminator).
func decodeName(buf []byte) (string, error) {
	if len(buf) == 0 {
		return "", wrap(ErrInvalidName, "empty name", nil)
	}
	for _, b := range buf {
		if b > 0x7F {
			return "", wrap(ErrInvalidName, "non-ASCII byte in name", nil)
		}
	}
	s := string(buf)
	if s == "" {
		return "", wrap(ErrInvalidName, "empty name", nil)
	}
	return s, nil
}

// decodeAttribute converts the raw bytes of an attribute into a typed Go value.
func decodeAttribute(t Type, buf []byte, nelems int, bo binary.ByteOrder) (any, error) {
	switch t {
	case Byte, Char:
		out := make([]int8, nelems)
		for i := 0; i < nelems; i++ {
			out[i] = int8(buf[i])
		}
		return out, nil
	case Short:
		out := make([]int16, nelems)
		for i := 0; i < nelems; i++ {
			out[i] = int16(bo.Uint16(buf[2*i : 2*i+2]))
		}
		return out, nil
	case Int:
		out := make([]int32, nelems)
		for i := 0; i < nelems; i++ {
			out[i] = int32(bo.Uint32(buf[4*i : 4*i+4]))
		}
		return out, nil
	case Float:
		out := make([]float32, nelems)
		for i := 0; i < nelems; i++ {
			out[i] = math.Float32frombits(bo.Uint32(buf[4*i : 4*i+4]))
		}
		return out, nil
	case Double:
		out := make([]float64, nelems)
		for i := 0; i < nelems; i++ {
			out[i] = math.Float64frombits(bo.Uint64(buf[8*i : 8*i+8]))
		}
		return out, nil
	}
	return nil, wrap(ErrUnsupported, fmt.Sprintf("attribute type %v", t), nil)
}

func validType(t Type) bool {
	switch t {
	case Byte, Char, Short, Int, Float, Double:
		return true
	}
	return false
}

// readMagic checks the 4-byte file magic.
func readMagic(r io.Reader) error {
	var buf [4]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return isUnexpectedEOF(err)
	}
	if !bytes.Equal(buf[:], magicBytes[:]) {
		return wrap(ErrBadMagic, fmt.Sprintf("got %q", string(buf[:])), nil)
	}
	return nil
}

// detectByteOrder peeks past the file's three top-level array headers
// (dim / attr / var) to determine the byte order. Each array is
// prefixed by an 8-byte (tag, count) pair. The byte order is the one
// that makes the *first non-empty* (tag != NC_UNSPECIFIED) pair
// produce a recognizable NC tag and a sensible count. If every array
// is empty (no dims, no attrs, no vars) the result is ambiguous and
// we fall back to little-endian (matching native on most platforms).
func detectByteOrder(rs readSeeker) (binary.ByteOrder, error) {
	const reasonableMax = 1 << 24
	isValidTag := func(t uint32) bool {
		return t == uint32(tagDim) || t == uint32(tagVar) ||
			t == uint32(tagAttr) || t == uint32(tagAbsent)
	}
	// We may need to rewind all the probe bytes we read. Keep the
	// total rewound amount in rewind.
	rewind := int64(0)
	for arrN := 0; arrN < 3; arrN++ {
		var probe [8]byte
		if _, err := io.ReadFull(rs, probe[:]); err != nil {
			_, _ = rs.Seek(-rewind, io.SeekCurrent)
			return nil, isUnexpectedEOF(err)
		}
		rewind += 8

		leTag := binary.LittleEndian.Uint32(probe[0:4])
		leCnt := binary.LittleEndian.Uint32(probe[4:8])
		beTag := binary.BigEndian.Uint32(probe[0:4])
		beCnt := binary.BigEndian.Uint32(probe[4:8])

		// Skip empty (NC_UNSPECIFIED) arrays: they look identical in
		// both byte orders and provide no information.
		if leTag == uint32(tagAbsent) && beTag == uint32(tagAbsent) {
			continue
		}

		leOK := isValidTag(leTag) && leCnt <= reasonableMax
		beOK := isValidTag(beTag) && beCnt <= reasonableMax
		var bo binary.ByteOrder
		switch {
		case leOK && !beOK:
			bo = binary.LittleEndian
		case beOK && !leOK:
			bo = binary.BigEndian
		case leOK && beOK:
			// Both plausible — prefer the order with the smaller
			// (more typical) count.
			if leCnt <= beCnt {
				bo = binary.LittleEndian
			} else {
				bo = binary.BigEndian
			}
		default:
			_, _ = rs.Seek(-rewind, io.SeekCurrent)
			return nil, wrap(ErrUnknownFormat, fmt.Sprintf("array %d: LE tag=%#x count=%#x, BE tag=%#x count=%#x", arrN, leTag, leCnt, beTag, beCnt), nil)
		}
		if _, err := rs.Seek(-rewind, io.SeekCurrent); err != nil {
			return nil, wrap(ErrSeekRequired, "", err)
		}
		return bo, nil
	}
	// All three arrays were empty; default to little-endian.
	if _, err := rs.Seek(-rewind, io.SeekCurrent); err != nil {
		return nil, wrap(ErrSeekRequired, "", err)
	}
	return binary.LittleEndian, nil
}

// Compile-time assertion that IEEE-754 float sizes match the NetCDF
// spec.
var _ = func() bool {
	if unsafe.Sizeof(float32(0)) != 4 || unsafe.Sizeof(float64(0)) != 8 {
		panic("netcdf3: platform does not use IEEE-754 32/64-bit floats")
	}
	return true
}()
