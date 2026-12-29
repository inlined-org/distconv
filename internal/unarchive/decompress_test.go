package unarchive

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mholt/archives"
)

const payload = "standalone compression test\x00\xff"

func compressedFile(t *testing.T, codec archives.Compression) string {
	t.Helper()

	return compressPayload(t, codec, payload)
}

func compressPayload(t *testing.T, codec archives.Compression, data string) string {
	t.Helper()

	var buf bytes.Buffer
	w, err := codec.OpenWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.Write([]byte(data))
	if err := errors.Join(err, w.Close()); err != nil {
		t.Fatal(err)
	}

	name := filepath.Join(t.TempDir(), "tool.bin"+codec.Extension())
	if err := os.WriteFile(name, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestDecompress(t *testing.T) {
	for _, codec := range []archives.Compression{
		archives.Brotli{}, archives.Bz2{}, archives.Gz{}, archives.Lz4{}, archives.Lzip{},
		archives.MinLZ{}, archives.Sz{}, archives.Xz{}, archives.Zlib{}, archives.Zstd{},
	} {
		t.Run(codec.Extension(), func(t *testing.T) {
			source := compressedFile(t, codec)
			cmd := NewCommand()
			cmd.SetArgs([]string{source})

			if err := cmd.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}

			data, err := os.ReadFile(filepath.Join(filepath.Dir(source), "tool.bin"))
			if err != nil || string(data) != payload {
				t.Fatalf("decompressed file = %q, error = %v", data, err)
			}
		})
	}
}

func TestDecompressCorruptStream(t *testing.T) {
	opts := options{limits: defaultLimits(), source: compressedFile(t, archives.Gz{}), output: filepath.Join(t.TempDir(), "renamed"), override: "gz"}
	info, err := os.Stat(opts.source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(opts.source, info.Size()-1); err != nil {
		t.Fatal(err)
	}

	if err := extract(t.Context(), opts); err == nil {
		t.Fatal("accepted truncated gzip stream")
	}
	if entries, err := os.ReadDir(filepath.Dir(opts.output)); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty output, got %v, error = %v", entries, err)
	}
}

func TestDecompressRejectsStripPrefixBeforeCreatingOutput(t *testing.T) {
	opts := options{
		limits:      defaultLimits(),
		source:      compressedFile(t, archives.Zstd{}),
		output:      filepath.Join(t.TempDir(), "out"),
		stripPrefix: "pkg",
	}

	if err := extract(t.Context(), opts); err == nil {
		t.Fatal("accepted --" + flagStripPrefix + " for a standalone stream")
	}
	if _, err := os.Stat(opts.output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no output file, got %v", err)
	}
}

func TestDecompressNamedOutput(t *testing.T) {
	source := compressedFile(t, archives.Zstd{})
	out := filepath.Join(t.TempDir(), "renamed")

	cmd := NewCommand()
	cmd.SetArgs([]string{source, "--" + flagOutput, out})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(out)
	if err != nil || string(data) != payload {
		t.Fatalf("decompressed file = %q, error = %v", data, err)
	}
}

func TestDecompressMissingParent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	opts := options{
		limits: defaultLimits(),
		source: compressedFile(t, archives.Gz{}),
		output: filepath.Join(dir, "tool"),
	}

	if err := extract(t.Context(), opts); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected missing directory error, got %v", err)
	}

	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no directory, got %v", err)
	}
}
