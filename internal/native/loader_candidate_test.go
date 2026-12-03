package native

// Release-candidate 0.9.0 loader provenance tests. All OFFLINE: the
// staged-library path must resolve without any network access, the
// cache key must move to v0.9.0 (never serving a stale 0.8.1 artifact),
// and the candidate constants must stay in lockstep. An old ABI-1
// library can never be substituted: the ABI gate (expected 2) refuses
// it before any call is bound.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibVersionIsTheCandidate(t *testing.T) {
	// The candidate is 0.9.0 across the board: the cache/download key
	// and the core version string must not silently regress to 0.8.1
	// (an ABI-1 0.8.1 asset is rejected at load, but only AFTER a
	// pointless download; the key must simply not point there).
	if LibVersion != "0.9.0" || CoreVersion != "0.9.0" {
		t.Fatalf("LibVersion = %q, CoreVersion = %q; both must be the 0.9.0 candidate", LibVersion, CoreVersion)
	}
	if ExpectedABIVersion != 2 {
		t.Fatalf("ExpectedABIVersion = %d, want 2", ExpectedABIVersion)
	}
}

// A staged library (SetLibraryPath) must resolve offline: the returned
// path is the staged file itself — no cache lookup, no download branch,
// hence no possibility of fetching an old ABI-1 0.8.1 asset.
func TestResolvePathStagedOverrideIsOffline(t *testing.T) {
	dir := t.TempDir()
	staged := filepath.Join(dir, "staged-cabi.bin")
	if err := os.WriteFile(staged, []byte("placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := libPathOverride
	defer func() { libPathOverride = old }()
	SetLibraryPath(staged)
	got, err := resolvePath()
	if err != nil {
		t.Fatalf("resolvePath with staged override: %v", err)
	}
	if got != staged {
		t.Fatalf("resolvePath = %q, want the staged %q (offline, no download)", got, staged)
	}
}

// A missing staged path must FAIL CLOSED: the loader reports the
// staging error instead of falling back to cache/download (which for
// the unreleased 0.9.0 candidate would be a network miss — and for the
// old tag would be an ABI-1 artifact).
func TestResolvePathMissingStagedFailsClosed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.bin")
	old := libPathOverride
	defer func() { libPathOverride = old }()
	SetLibraryPath(missing)
	if _, err := resolvePath(); err == nil || !strings.Contains(err.Error(), "SetLibraryPath") {
		t.Fatalf("resolvePath = %v, want a SetLibraryPath staging error", err)
	}
}

// The cache/download key is versioned: an artifact cached under an old
// version directory can never be picked up. Verify the exact cache
// layout by pre-creating the v0.9.0 cache entry and checking resolvePath
// uses it WITHOUT any network round trip (a download of the missing
// release would fail; success proves the cache short-circuit).
//
// The test is fully isolated from its surroundings: the CI jobs stage
// the built cabi via KTAV_LIB_PATH (and TestMain pins libPathOverride),
// and the production priority override > env > cache is CORRECT — so
// here both override and env are explicitly neutralised, and every
// per-OS cache root (XDG on Linux, LOCALAPPDATA on Windows, HOME on
// darwin, which ignores XDG) points into a scratch temp dir. Nothing is
// written to the real user cache; production resolution order is not
// touched.
func TestResolvePathUsesVersionedCacheOffline(t *testing.T) {
	t.Setenv("KTAV_LIB_PATH", "")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	name, err := assetName()
	if err != nil {
		t.Skipf("no asset for this platform: %v", err)
	}
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("UserCacheDir: %v", err)
	}
	dir := filepath.Join(cacheDir, "ktav-go", "v"+LibVersion)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(dir, name)
	if err := os.WriteFile(cached, []byte("placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := libPathOverride
	defer func() { libPathOverride = old }()
	SetLibraryPath("")
	got, err := resolvePath()
	if err != nil {
		t.Fatalf("resolvePath with pre-staged v%s cache: %v", LibVersion, err)
	}
	if got != cached {
		t.Fatalf("resolvePath = %q, want versioned cache %q", got, cached)
	}
}
