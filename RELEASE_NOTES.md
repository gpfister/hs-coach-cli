# Release Notes

All notable changes to `hs-coach-cli` (`hscli`) are documented in this file.

## Format

Each release must have its own top-level version section formatted exactly as:

```markdown
## Version x.y.z

### Added
- ...

### Changed
- ...

### Fixed
- ...
```

- `x.y.z` must match the pushed semver tag (without a leading `v`).
- The release workflow validates that `## Version x.y.z` exists and has non-empty content before creating and publishing a GitHub Release.
