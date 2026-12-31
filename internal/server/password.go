package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// PasswordFile holds the generated client password, in the data folder.
const PasswordFile = "client-password"

// EnsurePassword makes up the client password when none is set, so the backend starts without a terminal. It's kept in
// PasswordFile, readable only by this user, for the client to log in with. A password already set stays as it is.
func (b *Backend) EnsurePassword(ctx context.Context) error {
	has, err := b.API.HasPassword(ctx)
	if err != nil || has {
		return err
	}
	buf := make([]byte, 24)
	if _, err = rand.Read(buf); err != nil {
		return err
	}
	password := base64.RawURLEncoding.EncodeToString(buf)
	// Written before the backend accepts it: stopping halfway just makes a new one next time.
	if err = writeSecret(b.PasswordPath(), password+"\n"); err != nil {
		return fmt.Errorf("failed to save the client password: %w", err)
	}
	return b.API.SetPassword(ctx, password)
}

// ReplacePassword sets a password the user or the client chose. The generated one stops working, so its file goes.
func (b *Backend) ReplacePassword(ctx context.Context, password string) error {
	if err := b.API.SetPassword(ctx, password); err != nil {
		return err
	}
	if err := os.Remove(b.PasswordPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// PasswordPath is where the generated client password is kept.
func (b *Backend) PasswordPath() string { return filepath.Join(b.dataDir, PasswordFile) }

// writeSecret replaces path atomically with a file only this user can read.
func writeSecret(path, content string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".secret-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // nothing left to remove after the rename
	_, err = f.WriteString(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
