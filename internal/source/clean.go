package source

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Unused is how long a cached commit can go unused before Clean removes it. Fetch marks a commit used each time it returns it.
const Unused = 30 * 24 * time.Hour

// Clean removes cached commits not used since before, and the clone of any repo with no commits left, or with none unpacked since before. It returns the removed folders, relative to dir, and their total size; with dryRun it removes nothing.
func Clean(dir string, before time.Time, dryRun bool) (removed []string, size int64, err error) {
	trees, repos := filepath.Join(dir, "trees"), filepath.Join(dir, "repos")
	var gone []string
	remove := func(path string) error {
		rel, _ := filepath.Rel(dir, path)
		removed = append(removed, filepath.ToSlash(rel))
		size += du(path)
		gone = append(gone, path)
		if dryRun {
			return nil
		}
		return os.RemoveAll(path)
	}
	walk := func(root string, visit func(path string, d fs.DirEntry, old bool) error) error {
		return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if path == root && errors.Is(err, fs.ErrNotExist) {
					return filepath.SkipDir
				}
				return err
			}
			if !d.IsDir() || path == root {
				return nil
			}
			info, err := d.Info()
			return visit(path, d, err != nil || !info.ModTime().After(before))
		})
	}
	left := map[string]int{}
	err = walk(trees, func(path string, d fs.DirEntry, old bool) error {
		if !IsCommit(d.Name()) && !strings.HasPrefix(d.Name(), "extract-") {
			return nil
		}
		key := filepath.Dir(path)
		left[key] += 0
		if !old {
			left[key]++
		} else if err := remove(path); err != nil {
			return err
		}
		return filepath.SkipDir
	})
	if err == nil {
		err = walk(repos, func(path string, d fs.DirEntry, old bool) error {
			if !strings.HasSuffix(d.Name(), ".git") {
				return nil
			}
			rel, _ := filepath.Rel(repos, strings.TrimSuffix(path, ".git"))
			n, unpacked := left[filepath.Join(trees, rel)]
			if n == 0 && (unpacked || old) {
				if err := remove(path); err != nil {
					return err
				}
			}
			return filepath.SkipDir
		})
	}
	if !dryRun {
		for _, path := range gone {
			for p := filepath.Dir(path); p != trees && p != repos; p = filepath.Dir(p) {
				if os.Remove(p) != nil {
					break
				}
			}
		}
	}
	return removed, size, err
}

func du(path string) int64 {
	var n int64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}
