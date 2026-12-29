package unarchive

import (
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/klauspost/compress/zstd"
	"github.com/mholt/archives"
	"github.com/mikelolasagasti/xz"
)

const (
	is32Bit     = math.MaxInt == math.MaxInt32
	maxWindow32 = 1 << 30
)

type xzCodec struct {
	archives.Xz
	dictionary uint32
}

func (c xzCodec) OpenReader(src io.Reader) (io.ReadCloser, error) {
	reader, err := xz.NewReader(src, c.dictionary)
	if err != nil {
		return nil, err
	}

	return io.NopCloser(reader), nil
}

func validateWindow(window byteSize) error {
	if window < zstd.MinWindowSize || window > math.MaxUint32 {
		return errors.New("--" + flagMaxWindowSize + " must be at least 1 KiB and below 4 GiB")
	}

	if is32Bit && window > maxWindow32 {
		return errors.New("--" + flagMaxWindowSize + " cannot exceed 1 GiB on 32-bit systems")
	}

	return nil
}

func windowError(err error, window byteSize) error {
	if errors.Is(err, xz.ErrMemlimit) || errors.Is(err, zstd.ErrWindowSizeExceeded) || errors.Is(err, zstd.ErrDecoderSizeExceeded) {
		return fmt.Errorf("check --%s (%s): %w", flagMaxWindowSize, window, err)
	}

	return err
}

func windowCodecs(window byteSize) []archives.Compression {
	// Single-segment frames use the decoder memory limit for their history.
	opts := []zstd.DOption{
		zstd.WithDecoderMaxWindow(uint64(window)),
		zstd.WithDecoderMaxMemory(uint64(window)),
		// Two 1 GiB windows would overflow int on 32-bit systems.
		zstd.WithDecoderLowmem(is32Bit),
	}

	return []archives.Compression{
		archives.Zstd{DecoderOptions: opts},
		xzCodec{dictionary: uint32(window)},
	}
}
