// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPurgeDataUseCase_Execute_RemovesExistingFilesAndDir(t *testing.T) {
	tmpDir := t.TempDir()
	gamesDB := filepath.Join(tmpDir, "games.db")
	gamesWAL := gamesDB + "-wal"
	gamesSHM := gamesDB + "-shm"
	graphDB := filepath.Join(tmpDir, "graph.db")

	if err := os.WriteFile(gamesDB, []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write games.db: %v", err)
	}
	if err := os.WriteFile(gamesWAL, []byte("wal"), 0o600); err != nil {
		t.Fatalf("write games.db-wal: %v", err)
	}
	if err := os.WriteFile(gamesSHM, []byte("shm"), 0o600); err != nil {
		t.Fatalf("write games.db-shm: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(graphDB, "nested"), 0o750); err != nil {
		t.Fatalf("mkdir graph.db: %v", err)
	}
	if err := os.WriteFile(filepath.Join(graphDB, "nested", "data.ldb"), []byte("graph"), 0o600); err != nil {
		t.Fatalf("write graph.db data: %v", err)
	}

	uc := NewPurgeDataUseCase(gamesDB, graphDB)
	res, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	want := []string{gamesDB, gamesWAL, gamesSHM, graphDB}
	if !reflect.DeepEqual(res.RemovedPaths, want) {
		t.Fatalf("RemovedPaths = %v, want %v", res.RemovedPaths, want)
	}

	for _, path := range want {
		if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("expected %s to be removed, stat err = %v", path, statErr)
		}
	}
}

func TestPurgeDataUseCase_Execute_IdempotentWhenMissing(t *testing.T) {
	tmpDir := t.TempDir()
	gamesDB := filepath.Join(tmpDir, "games.db")
	graphDB := filepath.Join(tmpDir, "graph.db")

	uc := NewPurgeDataUseCase(gamesDB, graphDB)

	res, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() when missing error: %v", err)
	}
	if len(res.RemovedPaths) != 0 {
		t.Fatalf("expected 0 removed paths, got %v", res.RemovedPaths)
	}

	if err := os.WriteFile(gamesDB, []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write games.db: %v", err)
	}
	if err := os.MkdirAll(graphDB, 0o750); err != nil {
		t.Fatalf("mkdir graph.db: %v", err)
	}

	res, err = uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() partial error: %v", err)
	}
	want := []string{gamesDB, graphDB}
	if !reflect.DeepEqual(res.RemovedPaths, want) {
		t.Fatalf("RemovedPaths = %v, want %v", res.RemovedPaths, want)
	}

	res, err = uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() second run error: %v", err)
	}
	if len(res.RemovedPaths) != 0 {
		t.Fatalf("expected 0 removed paths on second run, got %v", res.RemovedPaths)
	}
}

func TestPurgeDataUseCase_Execute_RespectsContextCancellation(t *testing.T) {
	tmpDir := t.TempDir()
	gamesDB := filepath.Join(tmpDir, "games.db")
	if err := os.WriteFile(gamesDB, []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write games.db: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	uc := NewPurgeDataUseCase(gamesDB, filepath.Join(tmpDir, "graph.db"))
	_, err := uc.Execute(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if _, statErr := os.Stat(gamesDB); statErr != nil {
		t.Fatalf("expected %s to remain after cancel, stat err = %v", gamesDB, statErr)
	}
}
