// Copyright (c) Greg PFISTER. FSL-1.1-MIT.

package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// PurgeDataResult summarizes local database paths removed by PurgeDataUseCase.
type PurgeDataResult struct {
	RemovedPaths []string
}

// PurgeDataUseCase deletes local SQLite (games.db and sidecars) and LadyBugDB (graph.db) data.
type PurgeDataUseCase struct {
	gamesDBPath string
	graphDBPath string
}

// NewPurgeDataUseCase constructs a PurgeDataUseCase for the given database paths.
func NewPurgeDataUseCase(gamesDBPath, graphDBPath string) *PurgeDataUseCase {
	return &PurgeDataUseCase{
		gamesDBPath: gamesDBPath,
		graphDBPath: graphDBPath,
	}
}

// Execute removes local games.db (including -wal and -shm sidecars) and graph.db if present.
// Missing files or directories are ignored so repeated invocations remain idempotent.
func (uc *PurgeDataUseCase) Execute(ctx context.Context) (PurgeDataResult, error) {
	if err := ctx.Err(); err != nil {
		return PurgeDataResult{}, err
	}

	var result PurgeDataResult

	if uc.gamesDBPath != "" {
		sqliteTargets := []string{
			uc.gamesDBPath,
			uc.gamesDBPath + "-wal",
			uc.gamesDBPath + "-shm",
		}
		for _, path := range sqliteTargets {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			err := os.Remove(path)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return result, fmt.Errorf("remove %s: %w", path, err)
			}
			result.RemovedPaths = append(result.RemovedPaths, path)
		}
	}

	if uc.graphDBPath != "" {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if _, statErr := os.Stat(uc.graphDBPath); statErr == nil {
			if err := os.RemoveAll(uc.graphDBPath); err != nil {
				return result, fmt.Errorf("remove %s: %w", uc.graphDBPath, err)
			}
			result.RemovedPaths = append(result.RemovedPaths, uc.graphDBPath)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return result, fmt.Errorf("stat %s: %w", uc.graphDBPath, statErr)
		}
	}

	return result, nil
}
