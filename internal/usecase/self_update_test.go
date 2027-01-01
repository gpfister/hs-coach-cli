// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/domain"
	"github.com/gpfister/hs-coach-cli/internal/usecase"
)

type fakeReleaseClient struct {
	release   domain.ReleaseInfo
	payload   []byte
	checksums map[string]string
}

func (f *fakeReleaseClient) LatestRelease(_ context.Context) (domain.ReleaseInfo, error) {
	return f.release, nil
}

func (f *fakeReleaseClient) DownloadAsset(_ context.Context, _ string, dstPath string) error {
	return os.WriteFile(dstPath, f.payload, 0o755)
}

func (f *fakeReleaseClient) DownloadChecksums(_ context.Context, _ string) (map[string]string, error) {
	return f.checksums, nil
}

type fakeBinaryUpdater struct {
	replaced bool
	lastPath string
}

func (f *fakeBinaryUpdater) CurrentExecutablePath() (string, error) {
	return "/usr/local/bin/hscli", nil
}

func (f *fakeBinaryUpdater) ReplaceBinary(_ context.Context, newBinaryPath string) error {
	f.replaced = true
	f.lastPath = newBinaryPath
	return nil
}

type fakeSignatureVerifier struct {
	called   bool
	lastPath string
	err      error
}

func (f *fakeSignatureVerifier) VerifySignature(_ context.Context, binaryPath string) error {
	f.called = true
	f.lastPath = binaryPath
	return f.err
}

func TestSelfUpdateUseCase_ValidChecksumSucceeds(t *testing.T) {
	payload := []byte("new-hscli-binary")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	client := &fakeReleaseClient{
		payload: payload,
		release: domain.ReleaseInfo{
			TagName:      "v1.0.0",
			ChecksumsURL: "https://example.com/checksums.txt",
			Assets: []domain.ReleaseAsset{
				{Name: "hscli-darwin-arm64", DownloadURL: "https://example.com/hscli-darwin-arm64"},
			},
		},
		checksums: map[string]string{
			"hscli-darwin-arm64": hexSum,
		},
	}
	updater := &fakeBinaryUpdater{}
	verifier := &fakeSignatureVerifier{}

	uc := usecase.NewSelfUpdateUseCase(client, updater, verifier)
	rel, updated, err := uc.Update(context.Background(), "v0.9.0", "darwin", "arm64")
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if !updated || rel.TagName != "v1.0.0" {
		t.Fatalf("expected updated=true for v1.0.0, got updated=%v tag=%s", updated, rel.TagName)
	}
	if !verifier.called {
		t.Fatal("expected VerifySignature to be called before ReplaceBinary")
	}
	if !updater.replaced {
		t.Fatal("expected ReplaceBinary to be called")
	}
}

func TestSelfUpdateUseCase_ChecksumMismatchAbortsWithoutReplacing(t *testing.T) {
	client := &fakeReleaseClient{
		payload: []byte("tampered-binary"),
		release: domain.ReleaseInfo{
			TagName:      "v1.0.0",
			ChecksumsURL: "https://example.com/checksums.txt",
			Assets: []domain.ReleaseAsset{
				{Name: "hscli-darwin-arm64", DownloadURL: "https://example.com/hscli-darwin-arm64"},
			},
		},
		checksums: map[string]string{
			"hscli-darwin-arm64": "0000000000000000000000000000000000000000000000000000000000000000",
		},
	}
	updater := &fakeBinaryUpdater{}
	verifier := &fakeSignatureVerifier{}

	uc := usecase.NewSelfUpdateUseCase(client, updater, verifier)
	_, updated, err := uc.Update(context.Background(), "v0.9.0", "darwin", "arm64")
	if !errors.Is(err, domain.ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	if updated {
		t.Fatal("expected updated=false on checksum mismatch")
	}
	if verifier.called {
		t.Fatal("expected VerifySignature NOT to be called on checksum mismatch")
	}
	if updater.replaced {
		t.Fatal("expected ReplaceBinary NOT to be called on checksum mismatch")
	}
}

func TestSelfUpdateUseCase_SignatureInvalidAbortsWithoutReplacing(t *testing.T) {
	payload := []byte("unsigned-or-tampered-binary")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	client := &fakeReleaseClient{
		payload: payload,
		release: domain.ReleaseInfo{
			TagName:      "v1.0.0",
			ChecksumsURL: "https://example.com/checksums.txt",
			Assets: []domain.ReleaseAsset{
				{Name: "hscli-darwin-arm64", DownloadURL: "https://example.com/hscli-darwin-arm64"},
			},
		},
		checksums: map[string]string{
			"hscli-darwin-arm64": hexSum,
		},
	}
	updater := &fakeBinaryUpdater{}
	verifier := &fakeSignatureVerifier{err: domain.ErrSignatureInvalid}

	uc := usecase.NewSelfUpdateUseCase(client, updater, verifier)
	_, updated, err := uc.Update(context.Background(), "v0.9.0", "darwin", "arm64")
	if !errors.Is(err, domain.ErrSignatureInvalid) {
		t.Fatalf("expected ErrSignatureInvalid, got %v", err)
	}
	if updated {
		t.Fatal("expected updated=false when signature verification fails")
	}
	if !verifier.called {
		t.Fatal("expected VerifySignature to be called")
	}
	if updater.replaced {
		t.Fatal("expected ReplaceBinary NOT to be called when signature verification fails")
	}
}

func TestSelfUpdateUseCase_NilSignatureVerifierAborts(t *testing.T) {
	uc := usecase.NewSelfUpdateUseCase(&fakeReleaseClient{}, &fakeBinaryUpdater{}, nil)
	_, updated, err := uc.Update(context.Background(), "v0.9.0", "darwin", "arm64")
	if err == nil {
		t.Fatal("expected error when signature verifier is nil")
	}
	if updated {
		t.Fatal("expected updated=false when signature verifier is nil")
	}
}
