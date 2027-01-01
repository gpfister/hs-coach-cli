// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package domain defines core entities, value objects, sentinel errors, and port interfaces for hscli.
package domain

import "errors"

var (
	// ErrChecksumMismatch indicates a downloaded release binary failed SHA-256 verification.
	ErrChecksumMismatch = errors.New("sha256 checksum mismatch")
	// ErrMissingChecksum indicates checksums.txt did not contain an entry for the target asset.
	ErrMissingChecksum = errors.New("missing checksum entry for release asset")
	// ErrNoReleaseFound indicates no published GitHub release was found.
	ErrNoReleaseFound = errors.New("no published release found")
	// ErrInvalidFormat indicates a game event is not in the supported Standard format.
	ErrInvalidFormat = errors.New("unsupported game format: only Standard is supported")
	// ErrNotLatestPack indicates a game event does not belong to the latest Hearthstone pack.
	ErrNotLatestPack = errors.New("unsupported pack: only the latest Hearthstone pack is supported")
	// ErrCardDBStale indicates the local card database is missing or outdated.
	ErrCardDBStale = errors.New("local card database is stale or uninitialized")
	// ErrNotFound indicates a requested entity was not found in storage.
	ErrNotFound = errors.New("entity not found")
	// ErrEmbeddingUnavailable indicates the local LM Studio embedding service is unreachable or errored.
	ErrEmbeddingUnavailable = errors.New("embedding service unavailable")
	// ErrInvalidEmbeddingDimension indicates an embedding vector does not match the required 768 dimensions.
	ErrInvalidEmbeddingDimension = errors.New("invalid embedding dimension: expected 768")
	// ErrPatchMismatch indicates the detected Hearthstone patch differs from the targeted patch.
	ErrPatchMismatch = errors.New("hearthstone patch mismatch")
	// ErrSignatureInvalid indicates a downloaded release binary failed OS-native signature verification.
	ErrSignatureInvalid = errors.New("binary signature verification failed")
)
