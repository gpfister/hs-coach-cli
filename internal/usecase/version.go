// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package usecase implements application business logic for hscli.
package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// VersionUseCase computes runtime version and executable SHA-256 metadata.
type VersionUseCase struct {
	version        string
	commit         string
	copyright      string
	executablePath func() (string, error)
}

// NewVersionUseCase constructs a VersionUseCase.
func NewVersionUseCase(version, commit, copyright string, executablePath func() (string, error)) *VersionUseCase {
	if executablePath == nil {
		executablePath = os.Executable
	}
	return &VersionUseCase{
		version:        version,
		commit:         commit,
		copyright:      copyright,
		executablePath: executablePath,
	}
}

// Execute returns the current VersionInfo including the runtime binary's SHA-256 checksum.
func (uc *VersionUseCase) Execute(ctx context.Context) (domain.VersionInfo, error) {
	if err := ctx.Err(); err != nil {
		return domain.VersionInfo{}, err
	}

	execPath, err := uc.executablePath()
	if err != nil {
		return domain.VersionInfo{}, fmt.Errorf("resolve executable path: %w", err)
	}

	sum, err := fileSHA256(execPath)
	if err != nil {
		return domain.VersionInfo{}, fmt.Errorf("compute binary sha256: %w", err)
	}

	return domain.VersionInfo{
		Version:      uc.version,
		Commit:       uc.commit,
		BinarySHA256: sum,
		Copyright:    uc.copyright,
	}, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
