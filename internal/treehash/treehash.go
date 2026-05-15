package treehash

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
)

func Hash(root string) (string, error) {
	hasher := sha256.New()

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		if shouldIgnore(entry.Name()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		if entry.IsDir() {
			_, _ = io.WriteString(hasher, "dir:"+rel+"\n")
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		_, _ = io.WriteString(hasher, "file:"+rel+":"+info.Mode().String()+"\n")

		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		if _, err := io.Copy(hasher, f); err != nil {
			return err
		}
		_, _ = io.WriteString(hasher, "\n")
		return nil
	})
	if err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func shouldIgnore(name string) bool {
	switch name {
	case ".DS_Store", ".git":
		return true
	default:
		return false
	}
}
