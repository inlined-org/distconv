package internal

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/mholt/archives"
)

// Parse identifies a format by filename and optional seekable input.
// An explicit override takes precedence over both.
func Parse(ctx context.Context, filename, override string, stream io.ReadSeeker) (archives.Format, error) {
	name := filepath.Base(filename)
	if override != "" {
		name = "archive." + strings.TrimPrefix(override, ".")
		stream = nil
	}

	format, _, err := archives.Identify(ctx, name, stream)
	if err != nil && override != "" {
		return nil, fmt.Errorf("unknown format %q: %w", override, err)
	}

	return format, err
}
