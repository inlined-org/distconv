package internal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/mholt/archives"
)

func configureFormat(format archives.Format, codecs []archives.Compression) archives.Format {
	for _, codec := range codecs {
		if format.Extension() == codec.Extension() {
			return codec
		}

		if archive, ok := format.(archives.CompressedArchive); ok && archive.Compression.Extension() == codec.Extension() {
			archive.Compression = codec
			return archive
		}
	}

	return format
}

func probeArchive(ctx context.Context, name string, stream io.Reader, codec archives.Compression) (archives.Format, error) {
	reader, err := codec.OpenReader(stream)
	if err != nil {
		return nil, err
	}

	innerName := strings.TrimSuffix(strings.ToLower(name), codec.Extension())
	inner, _, err := archives.Identify(ctx, innerName, reader)
	if errors.Is(err, archives.NoMatch) {
		err = nil
	}

	if err := errors.Join(err, reader.Close()); err != nil {
		return nil, err
	}

	if archive, ok := inner.(archives.Extraction); ok {
		return archives.CompressedArchive{Compression: codec, Extraction: archive}, nil
	}

	return codec, nil
}

// Parse resolves an override by name alone. Optional codecs apply their
// decoder settings during probing as well as extraction.
func Parse(ctx context.Context, filename, override string, stream io.ReadSeeker, codecs ...archives.Compression) (archives.Format, error) {
	name := filepath.Base(filename)
	if override != "" {
		name = "archive." + strings.TrimPrefix(override, ".")
		stream = nil
	}

	if stream != nil && len(codecs) != 0 {
		start, err := stream.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}

		for _, codec := range codecs {
			match, err := codec.Match(ctx, name, stream)
			if _, seekErr := stream.Seek(start, io.SeekStart); err != nil || seekErr != nil {
				return nil, errors.Join(err, seekErr)
			}

			if match.Matched() {
				format, err := probeArchive(ctx, name, stream, codec)
				_, seekErr := stream.Seek(start, io.SeekStart)
				return format, errors.Join(err, seekErr)
			}
		}
	}

	format, _, err := archives.Identify(ctx, name, stream)
	if err != nil {
		if override != "" {
			return nil, fmt.Errorf("unknown format %q: %w", override, err)
		}

		return nil, err
	}

	return configureFormat(format, codecs), nil
}
