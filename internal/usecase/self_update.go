// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// SelfUpdateUseCase checks GitHub Releases, verifies SHA-256 checksums and OS signatures, and updates the CLI binary.
type SelfUpdateUseCase struct {
	releaseClient     domain.ReleaseClient
	binaryUpdater     domain.BinaryUpdater
	signatureVerifier domain.SignatureVerifier
}

// NewSelfUpdateUseCase constructs a SelfUpdateUseCase.
func NewSelfUpdateUseCase(
	releaseClient domain.ReleaseClient,
	binaryUpdater domain.BinaryUpdater,
	signatureVerifier domain.SignatureVerifier,
) *SelfUpdateUseCase {
	return &SelfUpdateUseCase{
		releaseClient:     releaseClient,
		binaryUpdater:     binaryUpdater,
		signatureVerifier: signatureVerifier,
	}
}

// CheckForUpdate queries the latest release and reports whether a newer version is available.
func (uc *SelfUpdateUseCase) CheckForUpdate(ctx context.Context, currentVersion string) (domain.ReleaseInfo, bool, error) {
	if uc.releaseClient == nil {
		return domain.ReleaseInfo{}, false, fmt.Errorf("release client is required")
	}

	rel, err := uc.releaseClient.LatestRelease(ctx)
	if err != nil {
		if errors.Is(err, domain.ErrNoReleaseFound) {
			return domain.ReleaseInfo{}, false, nil
		}
		return domain.ReleaseInfo{}, false, err
	}

	hasUpdate := isNewerVersion(currentVersion, rel.TagName)
	return rel, hasUpdate, nil
}

// Update downloads the platform binary and checksums.txt, verifies SHA-256 and OS signature, and replaces the executable.
func (uc *SelfUpdateUseCase) Update(
	ctx context.Context,
	currentVersion string,
	goos string,
	goarch string,
) (domain.ReleaseInfo, bool, error) {
	if uc.binaryUpdater == nil {
		return domain.ReleaseInfo{}, false, fmt.Errorf("binary updater is required")
	}
	if uc.signatureVerifier == nil {
		return domain.ReleaseInfo{}, false, fmt.Errorf("signature verifier is required")
	}

	rel, hasUpdate, err := uc.CheckForUpdate(ctx, currentVersion)
	if err != nil {
		return domain.ReleaseInfo{}, false, err
	}
	if !hasUpdate {
		return rel, false, nil
	}

	assetName := expectedAssetName(goos, goarch)
	asset, found := findAsset(rel.Assets, assetName)
	if !found {
		return rel, false, fmt.Errorf("release %s does not contain asset %s", rel.TagName, assetName)
	}

	checksumsURL := rel.ChecksumsURL
	if checksumsURL == "" {
		if csAsset, ok := findAsset(rel.Assets, "checksums.txt"); ok {
			checksumsURL = csAsset.DownloadURL
		}
	}
	if checksumsURL == "" {
		return rel, false, fmt.Errorf("%w: checksums.txt not found in release %s", domain.ErrMissingChecksum, rel.TagName)
	}

	checksums, err := uc.releaseClient.DownloadChecksums(ctx, checksumsURL)
	if err != nil {
		return rel, false, fmt.Errorf("download checksums: %w", err)
	}

	expectedSHA, ok := checksums[asset.Name]
	if !ok || strings.TrimSpace(expectedSHA) == "" {
		return rel, false, fmt.Errorf("%w: %s", domain.ErrMissingChecksum, asset.Name)
	}

	tmpDir, err := os.MkdirTemp("", "hscli-update-*")
	if err != nil {
		return rel, false, fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	tmpBinPath := filepath.Join(tmpDir, asset.Name)
	if err := uc.releaseClient.DownloadAsset(ctx, asset.DownloadURL, tmpBinPath); err != nil {
		return rel, false, fmt.Errorf("download release asset: %w", err)
	}

	actualSHA, err := fileSHA256(tmpBinPath)
	if err != nil {
		return rel, false, fmt.Errorf("compute downloaded sha256: %w", err)
	}

	if !strings.EqualFold(strings.TrimSpace(expectedSHA), actualSHA) {
		return rel, false, fmt.Errorf("%w: expected %s, got %s", domain.ErrChecksumMismatch, expectedSHA, actualSHA)
	}

	if err := uc.signatureVerifier.VerifySignature(ctx, tmpBinPath); err != nil {
		return rel, false, fmt.Errorf("verify binary signature: %w", err)
	}

	if err := uc.binaryUpdater.ReplaceBinary(ctx, tmpBinPath); err != nil {
		return rel, false, fmt.Errorf("replace binary: %w", err)
	}

	return rel, true, nil
}

func expectedAssetName(goos, goarch string) string {
	name := fmt.Sprintf("hscli-%s-%s", goos, goarch)
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

func findAsset(assets []domain.ReleaseAsset, name string) (domain.ReleaseAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return domain.ReleaseAsset{}, false
}

func isNewerVersion(current, latest string) bool {
	c := strings.TrimPrefix(strings.TrimSpace(current), "v")
	l := strings.TrimPrefix(strings.TrimSpace(latest), "v")
	if l == "" {
		return false
	}
	if c == "" || c == "dev" || c == "unknown" {
		return true
	}
	return c != l
}
