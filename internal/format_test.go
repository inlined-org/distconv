package internal

import (
	"bytes"
	"compress/gzip"
	"io"
	"testing"

	"github.com/mholt/archives"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		filename, override, want string
	}{
		{"folder.tar.gz", "", ".tar.gz"},
		{"folder.zip", "tar.gz", ".tar.gz"},
		{"folder.tar.gz", ".zip", ".zip"},
	} {
		format, err := Parse(t.Context(), tc.filename, tc.override, nil)
		if err != nil {
			t.Fatal(err)
		}

		if format.Extension() != tc.want {
			t.Errorf("Parse(%q, %q) = %q, want %q", tc.filename, tc.override, format.Extension(), tc.want)
		}
	}
}

func TestParseStream(t *testing.T) {
	stream := bytes.NewReader([]byte("PK\x03\x04"))
	for override, want := range map[string]string{"": ".zip", "tar": ".tar"} {
		format, err := Parse(t.Context(), "bundle", override, stream)
		if err != nil {
			t.Fatal(err)
		}

		if format.Extension() != want || stream.Len() != 4 {
			t.Errorf("override %q: got %q with %d bytes remaining", override, format.Extension(), stream.Len())
		}
	}
}

func TestConfiguredStream(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("prefix")
	start := int64(buf.Len())

	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write([]byte("content")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	stream := bytes.NewReader(buf.Bytes())
	if _, err := stream.Seek(start, io.SeekStart); err != nil {
		t.Fatal(err)
	}

	codec := archives.Gz{DisableMultistream: true}
	for _, override := range []string{"", "gz", "tar.gz"} {
		format, err := Parse(t.Context(), "bundle", override, stream, archives.Xz{}, codec)
		if err != nil {
			t.Fatal(err)
		}

		if override == "tar.gz" {
			format = format.(archives.CompressedArchive).Compression
		}

		if format != codec {
			t.Fatalf("override %q lost codec settings: %#v", override, format)
		}

		if pos, err := stream.Seek(0, io.SeekCurrent); err != nil || pos != start {
			t.Fatalf("stream position = %d, error = %v", pos, err)
		}
	}
}
