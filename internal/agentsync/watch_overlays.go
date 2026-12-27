package agentsync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// instructionOverlayFingerprint hashes the names and contents of the optional
// shallow instruction overlay fragments. Same-size, same-timestamp edits stay
// visible to watch because the small Markdown files are read directly rather
// than relying on metadata or a digest cache.
func instructionOverlayFingerprint(root string) (string, error) {
	if root == "" {
		return "", nil
	}
	files, err := instructionOverlayFiles(root)
	if err != nil {
		if os.IsNotExist(err) {
			return "instructions-missing", nil
		}
		return "", err
	}
	h := sha256.New()
	for _, file := range files {
		name := filepath.Base(file.path)
		if watchShouldSkipName(name) {
			continue
		}
		info, err := os.Stat(file.path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		// os.Stat follows symlinks, so regular linked fragments are included
		// while FIFOs, devices, and other special files are not opened.
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(file.path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if _, err := fmt.Fprintf(h, "%d:%s:%d:", len(name), name, len(data)); err != nil {
			return "", err
		}
		if _, err := h.Write(data); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
