package netcdf3

import (
	"fmt"
)

// Type is the on-disk NetCDF-3 type code.
//
// Only the classic NetCDF-3 types are supported by this package
// (no int64/uint64, which appear in CDF-5).
type Type int32

const (
	Byte   Type = 1 // signed 8-bit integer
	Char   Type = 2 // ISO/IEC 8859-1 character
	Short  Type = 3 // signed 16-bit integer
	Int    Type = 4 // signed 32-bit integer
	Float  Type = 5 // 32-bit IEEE 754
	Double Type = 6 // 64-bit IEEE 754
)

// String returns a human-readable type name.
func (t Type) String() string {
	switch t {
	case Byte:
		return "byte"
	case Char:
		return "char"
	case Short:
		return "short"
	case Int:
		return "int"
	case Float:
		return "float"
	case Double:
		return "double"
	default:
		return fmt.Sprintf("unknown(%d)", int32(t))
	}
}

// Size returns the on-disk size in bytes.
func (t Type) Size() int {
	switch t {
	case Byte, Char:
		return 1
	case Short:
		return 2
	case Int, Float:
		return 4
	case Double:
		return 8
	}
	return 0
}

// pad4 returns the smallest n in [0,3] such that (size+n) is a multiple of 4.
func pad4(size int) int {
	return (4 - size%4) % 4
}

// NC tag values used in the file header.
const (
	tagAbsent int32 = 0x00000000 // NC_UNSPECIFIED — marks an empty array
	tagDim    int32 = 0x0000000A // NC_DIMENSION
	tagAttr   int32 = 0x0000000C // NC_ATTRIBUTE
	tagVar    int32 = 0x0000000B // NC_VARIABLE
	// Streaming-only (not supported by this package):
	tagSYNC int32 = 0x0000004E
	tagData int32 = 0x00000002
)

// magicBytes is the 4-byte file magic for Classic NetCDF-3.
var magicBytes = [4]byte{'C', 'D', 'F', 0x01}
