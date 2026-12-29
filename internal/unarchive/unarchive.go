package unarchive

import (
	"archive/tar"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"inlined.dev/distconv/internal"

	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zip"
	"github.com/mholt/archives"
)

const (
	stagingPattern = ".distconv-*"
	stagedDirName  = "output"

	extractRoot                = "."
	extractDirMode os.FileMode = 0o755
	streamMode     os.FileMode = 0o644
	extractFlags               = os.O_WRONLY | os.O_CREATE | os.O_EXCL
)

type extractDir struct {
	root    *os.Root
	prefix  string
	matched bool
	limits  limits
	files   uint64
	written uint64
	links   []symlink
}

// Reject parent components before cleaning so they cannot change the subtree.
func cleanPath(raw string) (string, error) {
	name := strings.ReplaceAll(raw, `\`, "/")
	if name == "" || path.IsAbs(name) || strings.ContainsAny(name, ":\x00") {
		return "", fmt.Errorf("invalid archive path %q", raw)
	}

	for component := range strings.SplitSeq(name, "/") {
		if component == "" || component == extractRoot {
			continue
		}
		if component == ".." {
			return "", fmt.Errorf("parent traversal in archive path %q", raw)
		}

		// Windows trims trailing spaces and dots, including in aliases for "..".
		if strings.HasSuffix(component, ".") || strings.HasSuffix(component, " ") {
			return "", fmt.Errorf("unsafe path component %q in %q", component, raw)
		}
	}

	name = path.Clean(name)
	if _, err := filepath.Localize(name); err != nil {
		return "", fmt.Errorf("invalid archive path %q: %w", raw, err)
	}
	return name, nil
}

func (d *extractDir) writeFile(name string, mode os.FileMode, src io.ReadCloser) error {
	if err := d.root.MkdirAll(filepath.Dir(name), extractDirMode); err != nil {
		return errors.Join(err, src.Close())
	}

	// Never truncate an existing file, including a hard link outside the tree.
	dst, err := d.root.OpenFile(name, extractFlags, mode)
	if err != nil {
		return errors.Join(err, src.Close())
	}

	w := limitedWriter{dst: dst, limits: d.limits, total: d.written}
	n, copyErr := io.Copy(&w, src)
	d.written += uint64(n)
	if err := errors.Join(copyErr, src.Close(), dst.Close()); err != nil {
		return errors.Join(err, d.root.Remove(name))
	}
	return nil
}

func (d *extractDir) extract(_ context.Context, entry archives.FileInfo) error {
	name, err := cleanPath(entry.NameInArchive)
	if err != nil {
		return err
	}

	if d.prefix != extractRoot {
		if name == d.prefix && entry.IsDir() {
			d.matched = true
			return nil
		}

		relative, underPrefix := strings.CutPrefix(name, d.prefix+"/")
		if !underPrefix {
			return nil
		}
		name = relative
	}

	local := filepath.FromSlash(name)
	d.matched = true

	if entry.IsDir() {
		return d.root.MkdirAll(local, extractDirMode)
	}

	if d.limits.files != 0 && d.files >= d.limits.files {
		return fmt.Errorf("%q exceeds --%s (%d)", name, flagMaxFiles, d.limits.files)
	}
	d.files += 1

	if entry.Mode()&os.ModeSymlink != 0 {
		return d.queueLink(local, entry.LinkTarget)
	}

	if !entry.Mode().IsRegular() || entry.LinkTarget != "" {
		return fmt.Errorf("unsupported archive entry %q (%s)", name, entry.Mode())
	}

	src, err := entry.Open()
	if err != nil {
		return err
	}

	return d.writeFile(local, entry.Mode().Perm(), src)
}

func decompress(source *os.File, codec archives.Compression, output string, limits limits) error {
	dir, name := filepath.Split(output)
	if strings.Contains(name, `\`) || name == extractRoot || name == "" {
		return fmt.Errorf("invalid output filename %q", name)
	}

	if _, err := cleanPath(name); err != nil {
		return err
	}

	if dir == "" {
		dir = extractRoot
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	src, err := codec.OpenReader(source)
	if err != nil {
		return err
	}

	dest := extractDir{root: root, limits: limits}
	return dest.writeFile(name, streamMode, src)
}

func withOutputDir(output string, extract func(string) error) (err error) {
	if _, err := os.Lstat(output); err == nil {
		return extract(output)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, extractDirMode); err != nil {
		return err
	}

	// Stage on the same filesystem so publishing only requires a rename.
	tmp, err := os.MkdirTemp(parent, stagingPattern)
	if err != nil {
		return err
	}

	defer func() {
		err = errors.Join(err, os.RemoveAll(tmp))
	}()

	// Keep the staging directory private while respecting umask on the final directory.
	staged := filepath.Join(tmp, stagedDirName)
	if err := os.Mkdir(staged, extractDirMode); err != nil {
		return err
	}

	if err := extract(staged); err != nil {
		return err
	}

	return os.Rename(staged, output)
}

func readArchive(ctx context.Context, source io.Reader, archive archives.Extractor, handle archives.FileHandler) error {
	compressed, ok := archive.(archives.CompressedArchive)
	if !ok {
		return archive.Extract(ctx, source, handle)
	}

	stream, err := compressed.OpenReader(source)
	if err != nil {
		return err
	}

	// TAR can finish before the decoder validates its trailer. Keep any error
	// returned with the last block and read through EOF before publishing.
	reader := bufio.NewReader(stream)
	err = compressed.Extraction.Extract(ctx, reader, handle)
	if err == nil {
		_, err = io.Copy(io.Discard, reader)
	}

	return errors.Join(err, stream.Close())
}

func extractInto(ctx context.Context, source *os.File, archive archives.Extractor, dest extractDir, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	dest.root = root

	err = readArchive(ctx, source, archive, dest.extract)
	if err == nil {
		err = dest.createLinks()
	}

	if err := errors.Join(err, root.Close()); err != nil {
		return err
	}

	if dest.prefix != extractRoot && !dest.matched {
		return fmt.Errorf("archive contains no directory %q", dest.prefix)
	}

	return ctx.Err()
}

func extractArchive(ctx context.Context, source *os.File, archive archives.Extractor, opts options) error {
	prefix := extractRoot
	if opts.stripPrefix != "" {
		var err error
		prefix, err = cleanPath(opts.stripPrefix)
		if err != nil {
			return fmt.Errorf("invalid strip prefix: %w", err)
		}
	}

	dest := extractDir{prefix: prefix, limits: opts.limits}

	return withOutputDir(filepath.Clean(opts.output), func(dir string) error {
		return extractInto(ctx, source, archive, dest, dir)
	})
}

func extractionError(opts options, format archives.Format, cause error) error {
	name := strings.TrimPrefix(format.Extension(), ".")
	err := fmt.Errorf("failed to extract %q as %s: %w", opts.source, name, cause)

	if opts.override == "" {
		return err
	}

	switch {
	case errors.Is(cause, io.ErrUnexpectedEOF), errors.Is(cause, tar.ErrHeader),
		errors.Is(cause, zip.ErrFormat), errors.Is(cause, gzip.ErrHeader):
		return fmt.Errorf("%w\nHint: verify that the input matches --%s=%s and is complete.", err, flagFormat, opts.override)
	}

	return err
}

func extract(ctx context.Context, opts options) error {
	source, err := os.Open(opts.source)
	if err != nil {
		return err
	}
	defer source.Close()

	info, err := source.Stat()
	if err != nil {
		return err
	}

	if info.Mode().IsRegular() && info.Size() == 0 {
		return fmt.Errorf("input file %q is empty", opts.source)
	}

	format, err := internal.Parse(ctx, opts.source, opts.override, source, windowCodecs(opts.limits.window)...)
	if err != nil {
		return fmt.Errorf("identify %q: %w", opts.source, windowError(err, opts.limits.window))
	}

	switch f := format.(type) {
	case archives.Extractor:
		err = extractArchive(ctx, source, f, opts)
	case archives.Compression:
		if opts.stripPrefix != "" {
			return errors.New("--" + flagStripPrefix + " requires an archive")
		}

		err = decompress(source, f, opts.output, opts.limits)
	default:
		return fmt.Errorf("%s does not support extraction", format.Extension())
	}

	if err != nil {
		return extractionError(opts, format, windowError(err, opts.limits.window))
	}

	return nil
}
