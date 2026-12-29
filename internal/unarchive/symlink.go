package unarchive

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type symlink struct {
	name   string
	target string
}

func (d *extractDir) queueLink(name, raw string) error {
	target := strings.ReplaceAll(raw, `\`, "/")
	if target == "" || strings.HasPrefix(target, "/") || strings.ContainsAny(target, ":\x00") {
		return fmt.Errorf("invalid symlink %q -> %q", name, raw)
	}

	target = filepath.FromSlash(target)
	dir := filepath.Dir(name)
	if !filepath.IsLocal(filepath.Join(dir, target)) {
		return fmt.Errorf("symlink %q -> %q escapes output directory", name, raw)
	}

	if err := d.root.MkdirAll(dir, extractDirMode); err != nil {
		return err
	}

	d.links = append(d.links, symlink{name, target})
	return nil
}

// Create links after all file writes, then let os.Root resolve forward
// references and chains without following any link outside the output.
func (d *extractDir) createLinks() (err error) {
	created := 0
	defer func() {
		if err != nil {
			for _, link := range d.links[:created] {
				err = errors.Join(err, d.root.Remove(link.name))
			}
		}
	}()

	for _, link := range d.links {
		if err := d.root.Symlink(link.target, link.name); err != nil {
			return err
		}

		created += 1
	}

	for _, link := range d.links {
		if _, err := d.root.Stat(link.name); err != nil {
			return fmt.Errorf("resolve symlink %q -> %q: %w", link.name, link.target, err)
		}
	}

	return nil
}
