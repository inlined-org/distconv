package unarchive

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mholt/archives"
)

func TestByteSize(t *testing.T) {
	for raw, want := range map[string]byteSize{
		"0":       0,
		"12":      12,
		"1KiB":    1024,
		"3mib":    3 << 20,
		"50GiB":   50 << 30,
		"1TiB":    1 << 40,
		"2GB":     2_000_000_000,
		"1.5 GiB": 1536 << 20,
	} {
		var got byteSize
		if err := got.Set(raw); err != nil || got != want {
			t.Errorf("%q parsed as %v, want %v, error %v", raw, got, want, err)
		}
	}

	for _, raw := range []string{"", "-1", "0.5B", "2bogus", "16777216TiB"} {
		var got byteSize
		if got.Set(raw) == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestExtractionLimits(t *testing.T) {
	source := testZIP(t, "first", "second")

	for _, tc := range []struct {
		flag      string
		value     string
		remaining int
	}{
		{"--" + flagMaxFiles, "1", 1},
		{"--" + flagMaxSize, "13", 1},
		{"--" + flagMaxFileSize, "6", 0},
		{"--" + flagMaxFiles, "2", 2},
		{"--" + flagMaxSize, "14", 2},
		{"--" + flagMaxFileSize, "7", 2},
		{"--" + flagMaxSize, "0", 2},
	} {
		t.Run(tc.flag+"="+tc.value, func(t *testing.T) {
			out := t.TempDir()
			cmd := NewCommand()
			cmd.SilenceErrors = true
			cmd.SetArgs([]string{source, "--" + flagOutput, out, tc.flag, tc.value})
			err := cmd.ExecuteContext(t.Context())

			if tc.remaining == 2 && err != nil {
				t.Fatal(err)
			}

			if tc.remaining < 2 && (err == nil || !strings.Contains(err.Error(), tc.flag)) {
				t.Fatalf("expected %s error, got %v", tc.flag, err)
			}

			if files, err := os.ReadDir(out); err != nil || len(files) != tc.remaining {
				t.Fatalf("unexpected output %v, error %v", files, err)
			}
		})
	}
}

func TestStandaloneLimit(t *testing.T) {
	opts := options{
		limits: defaultLimits(),
		source: compressedFile(t, archives.Zstd{}),
		output: filepath.Join(t.TempDir(), "tool.bin"),
	}
	opts.limits.file = 1

	if err := extract(t.Context(), opts); err == nil {
		t.Fatal("expected size limit error")
	}
	if _, err := os.Stat(opts.output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected partial file to be removed, got %v", err)
	}
}
