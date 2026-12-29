package unarchive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

// Windows ERROR_PRIVILEGE_NOT_HELD is not covered by os.ErrPermission.
const errPrivilegeNotHeld = syscall.Errno(1314)

func testZIP(t *testing.T, names ...string) string {
	t.Helper()

	source := filepath.Join(t.TempDir(), "bundle")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}

	writer := zip.NewWriter(file)
	for _, name := range names {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("content")); err != nil {
			t.Fatal(err)
		}
	}

	if err := errors.Join(writer.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
	return source
}

func TestUnarchiveCommand(t *testing.T) {
	source := testZIP(t, "pkg/bin/tool", "pkg-extra/other")
	for _, format := range []string{"", "zip"} {
		output := filepath.Join(t.TempDir(), "output")
		cmd := NewCommand()
		cmd.SetArgs([]string{source, "--" + flagOutput, output, "--" + flagStripPrefix, "./pkg/", "--" + flagFormat, format})
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err)
		}

		data, err := os.ReadFile(filepath.Join(output, "bin", "tool"))
		if err != nil || string(data) != "content" {
			t.Fatalf("extracted file = %q, error = %v", data, err)
		}

		entries, err := os.ReadDir(output)
		if err != nil || len(entries) != 1 {
			t.Fatalf("unexpected output %v, error = %v", entries, err)
		}
	}
}

func TestUnarchivePaths(t *testing.T) {
	for _, name := range []string{
		"", "/absolute", "../outside", "a/../b", `a\..\outside`,
		`C:\file`, `C:file`, `\\server\share`, "file:stream", "bad\x00name", ".. /file",
	} {
		if _, err := cleanPath(name); err == nil {
			t.Errorf("accepted unsafe path %q", name)
		}
	}

	if got, err := cleanPath(`.\pkg\bin\tool`); err != nil || got != "pkg/bin/tool" {
		t.Fatalf("normalized path = %q, error = %v", got, err)
	}
}

func TestUnarchivePreservesExistingFile(t *testing.T) {
	opts := options{limits: defaultLimits(), source: testZIP(t, "file"), output: t.TempDir()}
	name := filepath.Join(opts.output, "file")
	if err := os.WriteFile(name, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := extract(t.Context(), opts); err == nil {
		t.Fatal("expected a file conflict")
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "original" {
		t.Fatalf("existing file = %q, error = %v", data, err)
	}
}

func TestUnarchiveRejectsSymlinkEscape(t *testing.T) {
	opts := options{limits: defaultLimits(), source: testZIP(t, "link/file"), output: t.TempDir()}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(opts.output, "link")); err != nil {
		if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) || errors.Is(err, errPrivilegeNotHeld)) {
			t.Skipf("missing Windows symlink permissions: %v", err)
		}
		t.Fatalf("create symlink: %v", err)
	}

	if err := extract(t.Context(), opts); err == nil {
		t.Fatal("expected symlink escape to fail")
	}
	if _, err := os.Stat(filepath.Join(outside, "file")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no file outside output, got %v", err)
	}
}

func TestDefaultArchiveOutput(t *testing.T) {
	source := testZIP(t, "tool")
	archive := source + ".ZIP"
	if err := os.Rename(source, archive); err != nil {
		t.Fatal(err)
	}

	cmd := NewCommand()
	cmd.SetArgs([]string{archive})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(source, "tool"))
	if err != nil || string(data) != "content" {
		t.Fatalf("extracted file = %q, error = %v", data, err)
	}
}

func TestDefaultOutput(t *testing.T) {
	for _, name := range []string{"pkg.v1.tar.zst", "pkg.v1.TAR.ZST", "pkg.v1.tzst"} {
		got, err := defaultOutput(name, "")
		if err != nil || got != "pkg.v1" {
			t.Errorf("default output for %q = %q, error = %v", name, got, err)
		}
	}

	for _, name := range []string{"bundle", ".zip", "..zip", "...zip"} {
		if _, err := defaultOutput(name, ""); err == nil {
			t.Errorf("accepted ambiguous output for %q", name)
		}
	}
}

func TestDefaultOutputWithOverride(t *testing.T) {
	for _, tc := range []struct {
		source, format, want string
	}{
		{"pkg.tar.gz", "gz", "pkg.tar"},
		{"pkg.tar.garmbled", "gz", "pkg.tar"},
		{"pkg.other.garmbled", "gz", "pkg.other"},
		{"pkg.tar.garmbled", "tar.gz", "pkg"},
		{"pkg.v1.other.garmbled", ".tar.gz", "pkg.v1"},
		{"pkg.bin", "tar.gz", "pkg"},
	} {
		got, err := defaultOutput(tc.source, tc.format)
		if err != nil || got != tc.want {
			t.Errorf("defaultOutput(%q, %q) = %q, %v; want %q", tc.source, tc.format, got, err, tc.want)
		}
	}
}

func TestInvalidTar(t *testing.T) {
	for _, tc := range []struct {
		input   string
		message string
	}{
		{"", "is empty"},
		{"plain text", "unexpected EOF"},
		{strings.Repeat("x", 512), "invalid tar header"},
	} {
		t.Run(tc.message, func(t *testing.T) {
			dir := t.TempDir()
			opts := options{limits: defaultLimits(), source: filepath.Join(dir, "input"), output: filepath.Join(dir, "out"), override: "tar"}
			if err := os.WriteFile(opts.source, []byte(tc.input), 0o600); err != nil {
				t.Fatal(err)
			}

			err := extract(t.Context(), opts)
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("expected %q, got %v", tc.message, err)
			}

			if tc.input != "" && !strings.Contains(err.Error(), "--"+flagFormat+"=tar") {
				t.Fatalf("missing format hint: %v", err)
			}

			if _, err := os.Stat(opts.output); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected no output directory, got %v", err)
			}
		})
	}
}

func TestEmptyTar(t *testing.T) {
	var buf bytes.Buffer
	if err := tar.NewWriter(&buf).Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	opts := options{limits: defaultLimits(), source: filepath.Join(dir, "empty.tar"), output: filepath.Join(dir, "out")}
	if err := os.WriteFile(opts.source, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := extract(t.Context(), opts); err != nil {
		t.Fatal(err)
	}

	if entries, err := os.ReadDir(opts.output); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty directory, got %v, %v", entries, err)
	}
}

func TestTruncatedTar(t *testing.T) {
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, name := range []string{"complete", "partial"} {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: 4}); err != nil {
			t.Fatal(err)
		}

		if _, err := w.Write([]byte("data")); err != nil {
			t.Fatal(err)
		}
	}

	// Cut the last file short before the writer adds padding.
	input := bytes.Clone(buf.Bytes()[:buf.Len()-1])
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	opts := options{limits: defaultLimits(), source: filepath.Join(dir, "broken.tar"), output: filepath.Join(dir, "out")}
	if err := os.WriteFile(opts.source, input, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := extract(t.Context(), opts); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected unexpected EOF, got %v", err)
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "broken.tar" {
		t.Fatalf("expected only the input after failure, got %v, %v", entries, err)
	}

	if err := os.WriteFile(opts.source, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := extract(t.Context(), opts); err != nil {
		t.Fatalf("retry with repaired archive: %v", err)
	}

	for _, name := range []string{"complete", "partial"} {
		data, err := os.ReadFile(filepath.Join(opts.output, name))
		if err != nil || string(data) != "data" {
			t.Fatalf("retried file %q = %q, error = %v", name, data, err)
		}
	}
}
