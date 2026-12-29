package unarchive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mholt/archives"
)

func TestWindowLimit(t *testing.T) {
	for _, codec := range []archives.Compression{archives.Xz{}, archives.Zstd{}} {
		source := compressPayload(t, codec, strings.Repeat(payload, 256))

		for _, override := range []string{"", codec.Extension()} {
			output := filepath.Join(t.TempDir(), "tool")
			cmd := NewCommand()
			cmd.SilenceErrors = true
			cmd.SetArgs([]string{source, "--" + flagFormat, override, "--" + flagOutput, output, "--" + flagMaxWindowSize, "1KiB"})

			err := cmd.ExecuteContext(t.Context())
			if err == nil || !strings.Contains(err.Error(), "--"+flagMaxWindowSize) {
				t.Errorf("%s override %q: expected window error, got %v", codec.Extension(), override, err)
			}

			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Errorf("unexpected output: %v", err)
			}
		}
	}
}

func TestLargeZstdWindow(t *testing.T) {
	// Zstandard magic, frame descriptor and a 1 GiB window descriptor.
	header := []byte{0x28, 0xb5, 0x2f, 0xfd, 0, 0xa0}
	dir := t.TempDir()
	source := filepath.Join(dir, "pkg.tar.zst")
	if err := os.WriteFile(source, header, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := NewCommand()
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{source})

	if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "--"+flagMaxWindowSize) {
		t.Fatalf("expected window limit error, got %v", err)
	}
}

func TestWindowBounds(t *testing.T) {
	for _, raw := range []string{"0", "1023", "4GiB"} {
		cmd := NewCommand()
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"input.xz", "--" + flagMaxWindowSize, raw})

		if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "--"+flagMaxWindowSize) {
			t.Errorf("expected invalid window size %q, got %v", raw, err)
		}
	}
}
