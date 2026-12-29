package unarchive

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const gzipTrailerSize = 8

func gzipTar(t *testing.T) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	header := &tar.Header{Name: "tool", Mode: 0o600, Size: int64(len(payload))}
	if err := tw.WriteHeader(header); err != nil {
		t.Fatal(err)
	}

	if _, err := tw.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}

	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestGzipTrailer(t *testing.T) {
	valid := gzipTar(t)
	trailer := len(valid) - gzipTrailerSize
	corrupt := bytes.Clone(valid)
	corrupt[trailer] ^= 1

	for name, input := range map[string][]byte{
		"missing":      valid[:trailer],
		"bad checksum": corrupt,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			opts := options{limits: defaultLimits(), source: filepath.Join(dir, "pkg.tar.gz"), output: filepath.Join(dir, "pkg")}

			if err := os.WriteFile(opts.source, input, 0o600); err != nil {
				t.Fatal(err)
			}

			if err := extract(t.Context(), opts); err == nil {
				t.Fatal("accepted invalid gzip trailer")
			}

			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "pkg.tar.gz" {
				t.Fatalf("unexpected files after failure: %v, %v", entries, err)
			}

			if err := os.WriteFile(opts.source, valid, 0o600); err != nil {
				t.Fatal(err)
			}

			if err := extract(t.Context(), opts); err != nil {
				t.Fatalf("retry with intact trailer: %v", err)
			}

			data, err := os.ReadFile(filepath.Join(opts.output, "tool"))
			if err != nil || string(data) != payload {
				t.Fatalf("extracted file = %q, error = %v", data, err)
			}
		})
	}
}
