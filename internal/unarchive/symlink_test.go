package unarchive

import (
	"archive/tar"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func linkArchive(t *testing.T, target string) string {
	t.Helper()

	name := filepath.Join(t.TempDir(), "links.tar")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}

	w := tar.NewWriter(file)
	for _, header := range []tar.Header{
		{Name: "pkg/bin/alias", Typeflag: tar.TypeSymlink, Linkname: "tool"},
		{Name: "pkg/bin/tool", Typeflag: tar.TypeSymlink, Linkname: target},
		{Name: "pkg/lib/tool", Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(payload))},
	} {
		if err := w.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
	}

	_, err = w.Write([]byte(payload))
	if err := errors.Join(err, w.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}

	return name
}

func TestArchiveSymlinks(t *testing.T) {
	opts := options{
		limits:      defaultLimits(),
		source:      linkArchive(t, "../lib/tool"),
		output:      filepath.Join(t.TempDir(), "out"),
		stripPrefix: "pkg",
	}

	if err := extract(t.Context(), opts); err != nil {
		if runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) || errors.Is(err, errPrivilegeNotHeld)) {
			t.Skipf("missing Windows symlink permissions: %v", err)
		}

		t.Fatal(err)
	}

	alias := filepath.Join(opts.output, "bin", "alias")
	if target, err := os.Readlink(alias); err != nil || target != "tool" {
		t.Fatalf("alias target = %q, error = %v", target, err)
	}

	if data, err := os.ReadFile(alias); err != nil || string(data) != payload {
		t.Fatalf("alias contents = %q, error = %v", data, err)
	}
}

func TestUnsafeArchiveSymlinks(t *testing.T) {
	for _, target := range []string{"/absolute", `C:\file`, "../../outside", "missing", "alias"} {
		opts := options{limits: defaultLimits(), source: linkArchive(t, target), output: t.TempDir(), stripPrefix: "pkg"}
		if err := extract(t.Context(), opts); err == nil {
			t.Errorf("accepted link to %q", target)
		}

		for _, name := range []string{"tool", "alias"} {
			if _, err := os.Lstat(filepath.Join(opts.output, "bin", name)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("link %q left behind for target %q: %v", name, target, err)
			}
		}
	}
}
