// Package native resolves and dynamically loads the `ktav_cabi` shared
// library via purego. The Go caller never links to it — we dlopen at
// first use. Resolution order:
//
//  1. $KTAV_LIB_PATH, if set.
//  2. `<cacheDir>/ktav-go/<version>/<name>`, if already downloaded.
//  3. Downloaded from the matching GitHub Release asset into (2).
//
// "Version" is the `LibVersion` constant, synced with the Rust crate
// version at release time. A mismatch between a stale on-disk cache and
// the Go module version will force a fresh download.
package native

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// LibVersion is the release tag the cached/downloaded `ktav_cabi`
// artifacts are keyed on: the 0.9.0 candidate. The Go module itself gets
// its published version ONLY from the release tag (no tag exists yet),
// so users must stage the library via $KTAV_LIB_PATH / SetLibraryPath
// until the 0.9.0 release is published. The REAL compatibility gate is
// the exported C ABI shape: verifyABI requires ktav_abi_version() ==
// ExpectedABIVersion, so an old ABI-1 binary is rejected with a clear
// version error no matter what its ktav_version() string says, and a
// staged library is always used offline (no download, no cache).
const LibVersion = "0.9.0"

// CoreVersion is the ktav core version the workspace cabi is pinned to
// (0.9.0 from the parent-approved git pin); it is what ktav_version()
// reports. Diagnostics/provenance only — the ABI gate above is what
// refuses incompatible artifacts.
const CoreVersion = "0.9.0"

// ExpectedABIVersion is the exported C ABI shape this module was
// compiled against: the ktav_* symbol set, their signatures and the
// error encoding. Bumped 1 → 2 (user-approved, 2026-10-25) when the two
// source-edit symbols ktav_edit_value / ktav_edit_value_segments joined
// the exported set. A library reporting any other ABI version is
// refused at load time — never silently substituted with the pure
// backend.
const ExpectedABIVersion = 2

// releaseAssetBase is the GitHub Release where prebuilt binaries live.
// Tagged `v<LibVersion>`; per-platform asset naming is handled below.
const releaseAssetBase = "https://github.com/ktav-lang/golang/releases/download/v"

// Syms holds the function pointers obtained from the loaded library.
type Syms struct {
	Loads               uintptr
	LoadsStrict         uintptr
	Dumps               uintptr
	DumpsForceStrings   uintptr
	EmitCanonical       uintptr
	CanonicalFromSource uintptr
	Format              uintptr
	EditValue           uintptr
	EditValueSegments   uintptr
	InsertValue         uintptr
	InsertValueSegments uintptr
	RemoveValue         uintptr
	RemoveValueSegments uintptr
	RenameKey           uintptr
	RenameKeySegments   uintptr
	AbiVersion          uintptr
	Free                uintptr
	Version             uintptr
}

var (
	once    sync.Once
	loaded  *Syms
	loadErr error

	// libPathOverride lets tests pin a built cabi without going through
	// the env-var public API. Production code never touches this; the
	// public override path is `$KTAV_LIB_PATH`.
	libPathOverride string
)

// SetLibraryPath pins the on-disk path the loader will dlopen. Must be
// called before the first ktav call (the loader caches via sync.Once).
// Intended for the test suite — production users override via
// `$KTAV_LIB_PATH`.
func SetLibraryPath(path string) { libPathOverride = path }

// Loaded reports whether the shared library has been dlopened in this
// process. The pure-backend tests assert it stays false: selecting
// BackendPure must never touch the loader.
func Loaded() bool { return loaded != nil }

// Load resolves and loads the shared library exactly once, then returns
// the same Syms on every subsequent call.
func Load() (*Syms, error) {
	once.Do(func() {
		path, err := resolvePath()
		if err != nil {
			loadErr = err
			return
		}
		handle, err := openLibrary(path)
		if err != nil {
			loadErr = fmt.Errorf("open %s: %w", path, err)
			return
		}
		s := &Syms{}
		if err := bindSym(handle, "ktav_loads", &s.Loads); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_loads_strict", &s.LoadsStrict); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_dumps", &s.Dumps); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_dumps_force_strings", &s.DumpsForceStrings); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_emit_canonical", &s.EmitCanonical); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_canonical_from_source", &s.CanonicalFromSource); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_format", &s.Format); err != nil {
			loadErr = err
			return
		}
		// Source-edit symbols (0.9): a pre-0.9 cabi lacks them, and the
		// dlsym failure surfaces as a clear "symbol ktav_edit_value"
		// load error — never a silent pure fallback.
		if err := bindSym(handle, "ktav_edit_value", &s.EditValue); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_edit_value_segments", &s.EditValueSegments); err != nil {
			loadErr = err
			return
		}
		// Вставка/удаление/переименование: символы того же ABI2 —
		// отсутствие символа даёт ясную ошибку загрузки,
		// чистый бэкенд никогда не подставляется молча.
		if err := bindSym(handle, "ktav_insert_value", &s.InsertValue); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_insert_value_segments", &s.InsertValueSegments); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_remove_value", &s.RemoveValue); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_remove_value_segments", &s.RemoveValueSegments); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_rename_key", &s.RenameKey); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_rename_key_segments", &s.RenameKeySegments); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_abi_version", &s.AbiVersion); err != nil {
			loadErr = err
			return
		}
		// ABI provenance gate: the loaded binary must declare exactly
		// the exported-shape version this module expects
		// (ktav_abi_version), no matter how it was resolved (cache,
		// download, $KTAV_LIB_PATH or SetLibraryPath). An ABI-1 (pre
		// source-edit) library FAILS here with a clear version error
		// rather than silently binding an incompatible cabi.
		if err := verifyABI(s); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_free", &s.Free); err != nil {
			loadErr = err
			return
		}
		if err := bindSym(handle, "ktav_version", &s.Version); err != nil {
			loadErr = err
			return
		}
		loaded = s
	})
	return loaded, loadErr
}

// verifyABI dlsym-calls ktav_abi_version and requires an exact match
// with ExpectedABIVersion. It is the ONLY loaded-artifact heuristic:
// ktav_version stays a diagnostics string (NativeVersion), since the
// core crate version moves every release while the ABI shape moves
// almost never.
func verifyABI(s *Syms) error {
	ret, _, _ := purego.SyscallN(s.AbiVersion)
	got := uint64(ret)
	if got != ExpectedABIVersion {
		return checkArtifactABI(got)
	}
	return nil
}

// checkArtifactABI compares a reported ABI version against
// ExpectedABIVersion. Split out from verifyABI so both the match and
// mismatch paths are unit-testable without dlopening a library.
func checkArtifactABI(got uint64) error {
	if got != ExpectedABIVersion {
		return fmt.Errorf("ktav_cabi ABI version %d does not match expected %d (source-edit symbols require ABI 2); rebuild or refresh the native library",
			got, ExpectedABIVersion)
	}
	return nil
}

func bindSym(handle uintptr, name string, out *uintptr) error {
	sym, err := dlsym(handle, name)
	if err != nil {
		return fmt.Errorf("symbol %s: %w", name, err)
	}
	*out = sym
	return nil
}

// resolvePath returns an on-disk path to the shared library, downloading
// it into the user cache if necessary.
func resolvePath() (string, error) {
	if libPathOverride != "" {
		if _, err := os.Stat(libPathOverride); err != nil {
			return "", fmt.Errorf("SetLibraryPath(%q): %w", libPathOverride, err)
		}
		return libPathOverride, nil
	}
	if p := os.Getenv("KTAV_LIB_PATH"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("KTAV_LIB_PATH=%q: %w", p, err)
		}
		return p, nil
	}

	name, err := assetName()
	if err != nil {
		return "", err
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("UserCacheDir: %w", err)
	}
	dir := filepath.Join(cacheDir, "ktav-go", "v"+LibVersion)
	target := filepath.Join(dir, name)

	if _, err := os.Stat(target); err == nil {
		return target, nil
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", dir, err)
	}
	url := releaseAssetBase + LibVersion + "/" + name
	if err := download(url, target); err != nil {
		return "", fmt.Errorf("fetch %s: %w", url, err)
	}
	return target, nil
}

func assetName() (string, error) {
	os_, arch := runtime.GOOS, runtime.GOARCH
	key := os_ + "-" + arch
	switch key {
	case "linux-amd64":
		return "libktav_cabi-linux-amd64.so", nil
	case "linux-arm64":
		return "libktav_cabi-linux-arm64.so", nil
	case "darwin-amd64":
		return "libktav_cabi-darwin-amd64.dylib", nil
	case "darwin-arm64":
		return "libktav_cabi-darwin-arm64.dylib", nil
	case "windows-amd64":
		return "ktav_cabi-windows-amd64.dll", nil
	case "windows-arm64":
		return "ktav_cabi-windows-arm64.dll", nil
	default:
		return "", fmt.Errorf("unsupported platform: %s/%s", os_, arch)
	}
}

var httpClient = &http.Client{Timeout: 5 * time.Minute}

func download(url, dst string) error {
	resp, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %s", resp.Status)
	}

	// Unique tmp name so concurrent downloaders (parallel `go test ./...`,
	// CI matrix on the same FS) don't clobber each other's bytes mid-write
	// and leave a corrupted dst after rename.
	dir := filepath.Dir(dst)
	base := filepath.Base(dst)
	f, err := os.CreateTemp(dir, base+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func() { _ = os.Remove(tmp) }

	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		// Lost a race against another writer that already produced `dst`
		// — that's fine, the binary is content-identical.
		cleanup()
		if _, statErr := os.Stat(dst); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}
