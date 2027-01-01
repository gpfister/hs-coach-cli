// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package github

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// SelfUpdater replaces the currently running executable with a verified new binary.
type SelfUpdater struct {
	goos           string
	executablePath func() (string, error)
}

// NewSelfUpdater constructs a SelfUpdater for the active OS.
func NewSelfUpdater(goos string, executablePath func() (string, error)) *SelfUpdater {
	if goos == "" {
		goos = runtime.GOOS
	}
	if executablePath == nil {
		executablePath = os.Executable
	}
	return &SelfUpdater{
		goos:           goos,
		executablePath: executablePath,
	}
}

// CurrentExecutablePath returns the resolved path of the running binary.
func (u *SelfUpdater) CurrentExecutablePath() (string, error) {
	p, err := u.executablePath()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// ReplaceBinary safely replaces the running binary, using a .old backup rename on Windows.
func (u *SelfUpdater) ReplaceBinary(ctx context.Context, newBinaryPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	targetPath, err := u.CurrentExecutablePath()
	if err != nil {
		return fmt.Errorf("resolve current executable: %w", err)
	}

	if u.goos == "windows" {
		backupPath := targetPath + ".old"
		_ = os.Remove(backupPath)
		if err := os.Rename(targetPath, backupPath); err != nil {
			return fmt.Errorf("move running windows executable to backup: %w", err)
		}
		if err := copyFile(newBinaryPath, targetPath, 0o755); err != nil {
			_ = os.Rename(backupPath, targetPath)
			return fmt.Errorf("install new windows executable: %w", err)
		}
		return nil
	}

	stagedPath := targetPath + ".new"
	if err := copyFile(newBinaryPath, stagedPath, 0o755); err != nil {
		return fmt.Errorf("stage new executable: %w", err)
	}
	if err := os.Rename(stagedPath, targetPath); err != nil {
		_ = os.Remove(stagedPath)
		return fmt.Errorf("swap executable: %w", err)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}
