// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package github_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gpfister/hs-coach-cli/internal/adapter/github"
	"github.com/gpfister/hs-coach-cli/internal/domain"
)

func TestOSSignatureVerifier_Darwin(t *testing.T) {
	t.Run("valid signature", func(t *testing.T) {
		var gotCmd string
		var gotArgs []string
		v := github.NewOSSignatureVerifierWithRunner("darwin", func(_ context.Context, name string, args ...string) ([]byte, error) {
			gotCmd = name
			gotArgs = args
			return []byte(""), nil
		})

		if err := v.VerifySignature(context.Background(), "/tmp/hscli"); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if gotCmd != "codesign" || strings.Join(gotArgs, " ") != "--verify --deep --strict /tmp/hscli" {
			t.Fatalf("unexpected codesign invocation: %s %v", gotCmd, gotArgs)
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		v := github.NewOSSignatureVerifierWithRunner("darwin", func(_ context.Context, _ string, _ ...string) ([]byte, error) {
			return []byte("/tmp/hscli: code object is not signed at all"), fmt.Errorf("exit status 1")
		})

		err := v.VerifySignature(context.Background(), "/tmp/hscli")
		if !errors.Is(err, domain.ErrSignatureInvalid) {
			t.Fatalf("expected ErrSignatureInvalid, got %v", err)
		}
	})
}

func TestOSSignatureVerifier_Windows(t *testing.T) {
	t.Run("Valid status", func(t *testing.T) {
		var gotCmd string
		var gotArgs []string
		v := github.NewOSSignatureVerifierWithRunner("windows", func(_ context.Context, name string, args ...string) ([]byte, error) {
			gotCmd = name
			gotArgs = args
			return []byte("Valid\r\n"), nil
		})

		if err := v.VerifySignature(context.Background(), `C:\tmp\hscli.exe`); err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if gotCmd != "powershell" || len(gotArgs) == 0 || !strings.Contains(gotArgs[len(gotArgs)-1], "Get-AuthenticodeSignature") {
			t.Fatalf("unexpected powershell invocation: %s %v", gotCmd, gotArgs)
		}
	})

	for _, status := range []string{"NotSigned", "HashMismatch", "UnknownError"} {
		t.Run("status_"+status, func(t *testing.T) {
			v := github.NewOSSignatureVerifierWithRunner("windows", func(_ context.Context, _ string, _ ...string) ([]byte, error) {
				return []byte(status + "\r\n"), nil
			})

			err := v.VerifySignature(context.Background(), `C:\tmp\hscli.exe`)
			if !errors.Is(err, domain.ErrSignatureInvalid) {
				t.Fatalf("expected ErrSignatureInvalid for status %s, got %v", status, err)
			}
		})
	}
}

func TestOSSignatureVerifier_UnsupportedOSAndEmptyPath(t *testing.T) {
	v := github.NewOSSignatureVerifierWithRunner("linux", func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, nil
	})
	if err := v.VerifySignature(context.Background(), "/tmp/hscli"); !errors.Is(err, domain.ErrSignatureInvalid) {
		t.Fatalf("expected ErrSignatureInvalid for unsupported OS, got %v", err)
	}
	if err := v.VerifySignature(context.Background(), ""); !errors.Is(err, domain.ErrSignatureInvalid) {
		t.Fatalf("expected ErrSignatureInvalid for empty path, got %v", err)
	}
}
