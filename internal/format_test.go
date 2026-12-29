package internal

import (
	"bytes"
	"testing"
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
