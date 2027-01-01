// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package domain

import "time"

// ReleaseAsset describes a downloadable binary or checksum file in a GitHub release.
type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

// ReleaseInfo describes a published GitHub release.
type ReleaseInfo struct {
	TagName      string         `json:"tag_name"`
	Name         string         `json:"name"`
	Assets       []ReleaseAsset `json:"assets"`
	ChecksumsURL string         `json:"checksumsUrl,omitempty"`
	PublishedAt  time.Time      `json:"published_at"`
}

// VersionInfo holds runtime version, build commit, binary SHA-256, and copyright metadata.
type VersionInfo struct {
	Version      string `json:"version"`
	Commit       string `json:"commit"`
	BinarySHA256 string `json:"binarySha256"`
	Copyright    string `json:"copyright"`
}
