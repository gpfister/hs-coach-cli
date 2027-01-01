// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

func TestVersionUseCase_Execute(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "hscli")
	content := []byte("hscli-test-binary-payload")
	if err := os.WriteFile(binPath, content, 0o755); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	sum := sha256.Sum256(content)
	expectedHash := hex.EncodeToString(sum[:])

	uc := usecase.NewVersionUseCase("v1.2.3", "abc1234", "Copyright (c) Greg PFISTER. FSL-1.1-MIT.", func() (string, error) {
		return binPath, nil
	})

	info, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if info.Version != "v1.2.3" {
		t.Errorf("expected version v1.2.3, got %q", info.Version)
	}
	if info.Commit != "abc1234" {
		t.Errorf("expected commit abc1234, got %q", info.Commit)
	}
	if info.BinarySHA256 != expectedHash {
		t.Errorf("expected sha256 %s, got %s", expectedHash, info.BinarySHA256)
	}
	if info.Copyright != "Copyright (c) Greg PFISTER. FSL-1.1-MIT." {
		t.Errorf("unexpected copyright: %q", info.Copyright)
	}
}
