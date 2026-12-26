// Package netcdf3 provides read/write access to NetCDF-3 Classic format files.
package netcdf3

import (
	"errors"
	"fmt"
	"io"
)

// Sentinel errors returned by the package.
var (
	ErrBadMagic      = errors.New("netcdf3: bad magic bytes (not a NetCDF-3 Classic file)")
	ErrUnknownFormat = errors.New("netcdf3: unknown file format")
	ErrTruncated     = errors.New("netcdf3: unexpected end of file")
	ErrBadTag        = errors.New("netcdf3: invalid tag in header")
	ErrUnsupported   = errors.New("netcdf3: unsupported feature")
	ErrDimension     = errors.New("netcdf3: dimension error")
	ErrVariable      = errors.New("netcdf3: variable error")
	ErrAttribute     = errors.New("netcdf3: attribute error")
	ErrClosed        = errors.New("netcdf3: file is closed")
	ErrReadOnly      = errors.New("netcdf3: file is read-only")
	ErrSeekRequired  = errors.New("netcdf3: reader is not an io.Seeker")
	ErrShapeMismatch = errors.New("netcdf3: shape mismatch")
	ErrTypeMismatch  = errors.New("netcdf3: type mismatch")
	ErrDuplicateName = errors.New("netcdf3: duplicate name")
	ErrNotFound      = errors.New("netcdf3: not found")
	ErrInvalidName   = errors.New("netcdf3: invalid name")
)

// wrappedError pairs a sentinel with extra context.
type wrappedError struct {
	sentinel error
	msg      string
	err      error
}

func (e *wrappedError) Error() string {
	if e.msg != "" && e.err != nil {
		return fmt.Sprintf("%s: %s: %v", e.sentinel.Error(), e.msg, e.err)
	}
	if e.msg != "" {
		return fmt.Sprintf("%s: %s", e.sentinel.Error(), e.msg)
	}
	if e.err != nil {
		return fmt.Sprintf("%s: %v", e.sentinel.Error(), e.err)
	}
	return e.sentinel.Error()
}

func (e *wrappedError) Unwrap() error {
	if e.err != nil {
		return e.err
	}
	return e.sentinel
}

func wrap(sentinel error, msg string, err error) error {
	return &wrappedError{sentinel: sentinel, msg: msg, err: err}
}

// isUnexpectedEOF unwraps io.ErrUnexpectedEOF if present.
func isUnexpectedEOF(err error) error {
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return wrap(ErrTruncated, "", err)
	}
	return err
}
