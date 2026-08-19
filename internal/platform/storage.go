package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"example.com/cry063/offlinepack/internal/domain"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type FileStore struct {
	Root     string
	MaxBytes int64
}

func NewFileStore(root string, max int64) *FileStore { return &FileStore{Root: root, MaxBytes: max} }
func (f *FileStore) Save(ctx context.Context, name string, r io.Reader) (string, int64, string, error) {
	if !domain.SafeFilename(name) {
		return "", 0, "", fmt.Errorf("unsafe filename")
	}
	if err := ctx.Err(); err != nil {
		return "", 0, "", err
	}
	if err := os.MkdirAll(f.Root, 0750); err != nil {
		return "", 0, "", err
	}
	path := filepath.Join(f.Root, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", 0, "", err
	}
	defer file.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, h), io.LimitReader(r, f.MaxBytes+1))
	if err != nil {
		return "", 0, "", err
	}
	if n > f.MaxBytes {
		_ = os.Remove(path)
		return "", 0, "", fmt.Errorf("file exceeds limit")
	}
	return path, n, hex.EncodeToString(h.Sum(nil)), nil
}
func (f *FileStore) Remove(name string) error {
	if !domain.SafeFilename(name) {
		return fmt.Errorf("unsafe filename")
	}
	return os.Remove(filepath.Join(f.Root, name))
}
