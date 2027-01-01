// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package github

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/gpfister/hs-coach-cli/internal/domain"
)

// CommandRunner executes an external OS verification command and returns its combined output.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// OSSignatureVerifier verifies OS-native cryptographic binary signatures on darwin and windows.
type OSSignatureVerifier struct {
	goos string
	run  CommandRunner
}

// NewOSSignatureVerifier constructs an OSSignatureVerifier for the given runtime OS.
func NewOSSignatureVerifier(goos string) *OSSignatureVerifier {
	return NewOSSignatureVerifierWithRunner(goos, func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	})
}

// NewOSSignatureVerifierWithRunner constructs an OSSignatureVerifier with a custom CommandRunner for testing.
func NewOSSignatureVerifierWithRunner(goos string, run CommandRunner) *OSSignatureVerifier {
	return &OSSignatureVerifier{
		goos: goos,
		run:  run,
	}
}

// VerifySignature verifies the OS-native cryptographic signature of binaryPath.
func (v *OSSignatureVerifier) VerifySignature(ctx context.Context, binaryPath string) error {
	if strings.TrimSpace(binaryPath) == "" {
		return fmt.Errorf("%w: binary path is required", domain.ErrSignatureInvalid)
	}
	if v.run == nil {
		return fmt.Errorf("%w: command runner is required", domain.ErrSignatureInvalid)
	}

	switch v.goos {
	case "darwin":
		out, err := v.run(ctx, "codesign", "--verify", "--deep", "--strict", binaryPath)
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return fmt.Errorf("%w: codesign verification failed: %s: %v", domain.ErrSignatureInvalid, msg, err)
			}
			return fmt.Errorf("%w: codesign verification failed: %v", domain.ErrSignatureInvalid, err)
		}
		return nil

	case "windows":
		escaped := strings.ReplaceAll(binaryPath, "'", "''")
		psCmd := fmt.Sprintf("(Get-AuthenticodeSignature -FilePath '%s').Status", escaped)
		out, err := v.run(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", psCmd)
		status := strings.TrimSpace(string(out))
		if err != nil {
			return fmt.Errorf("%w: Authenticode verification failed: %s (%v)", domain.ErrSignatureInvalid, status, err)
		}
		if !strings.EqualFold(status, "Valid") {
			return fmt.Errorf("%w: Authenticode status=%q", domain.ErrSignatureInvalid, status)
		}
		return nil

	default:
		return fmt.Errorf("%w: unsupported OS %q", domain.ErrSignatureInvalid, v.goos)
	}
}
