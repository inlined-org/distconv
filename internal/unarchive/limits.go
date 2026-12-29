package unarchive

import (
	"errors"
	"fmt"
	"io"

	"github.com/dustin/go-humanize"
)

type byteSize uint64

type limits struct {
	files  uint64
	total  byteSize
	file   byteSize
	window byteSize
}

type limitedWriter struct {
	dst    io.Writer
	limits limits
	total  uint64
	file   uint64
}

func (byteSize) Type() string { return "size" }

func (s byteSize) String() string {
	return humanize.IBytes(uint64(s))
}

func (s *byteSize) Set(raw string) error {
	n, err := humanize.ParseBytes(raw)
	if err != nil {
		return err
	}

	// ParseBytes truncates fractional bytes. Only an explicit zero disables the limit.
	if n == 0 && raw != "0" {
		return errors.New("use 0 to disable the limit or specify at least one byte")
	}

	*s = byteSize(n)
	return nil
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if max := w.limits.file; max != 0 && uint64(len(p)) > uint64(max)-w.file {
		return 0, fmt.Errorf("exceeded --%s (%s)", flagMaxFileSize, max)
	}

	if max := w.limits.total; max != 0 && uint64(len(p)) > uint64(max)-w.total {
		return 0, fmt.Errorf("exceeded --%s (%s)", flagMaxSize, max)
	}

	n, err := w.dst.Write(p)
	w.file += uint64(n)
	w.total += uint64(n)

	return n, err
}
