// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

// Package buildinfo holds build-time version metadata injected via -ldflags.
package buildinfo

var (
	// Version is the semantic version injected at build time.
	Version = "dev"
	// Commit is the Git commit SHA injected at build time.
	Commit = "unknown"
	// Copyright is the FSL-1.1-MIT copyright notice.
	Copyright = "Copyright (c) Greg PFISTER. FSL-1.1-MIT."
)
