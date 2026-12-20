package pkgmgr

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/LiteLDev/lip/sdk/go/packagefile"
)

// This file converts the state file of a workspace written by an earlier
// launcher version, whose package engine named the side "platform" and the
// platform "runtime", to the current keys ("side" and "platform"). The engine
// refuses a state file with the old keys, so without the conversion every
// existing installation would fail its next package operation. The conversion
// only renames keys; the state file is rewritten atomically, and only when the
// SDK can read the result.

// migrateWorkspaceState rewrites <root>/.lip/state.json when it uses the old
// keys, in the state file itself and in the package files it records. It
// reports whether it rewrote the file. A missing state file, one without the
// old keys, or one whose conversion the SDK could not read is left alone.
func migrateWorkspaceState(root string) (bool, error) {
	path := filepath.Join(root, filepath.FromSlash(packagefile.StateFileName))
	data, err := os.ReadFile(path)
	if err != nil {
		return false, nil
	}
	converted, changed := migrateStateDocument(data)
	if !changed || !validWorkspace(converted, path) {
		return false, nil
	}
	if err := writeStateFile(path, converted); err != nil {
		return false, err
	}
	return true, nil
}

// validWorkspace reports whether the lip SDK reads data as a valid state file.
func validWorkspace(data []byte, path string) bool {
	tmp, err := os.MkdirTemp("", "lip-state-check-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(tmp)
	dst := filepath.Join(tmp, filepath.FromSlash(packagefile.StateFileName))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false
	}
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return false
	}
	if _, err := packagefile.ReadState(tmp); err != nil {
		log.Printf("pkg: not converting the state file %s with the keys of format 4 before the side and platform rename: %v", path, err)
		return false
	}
	return true
}

func randomHex() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// writeStateFile writes data where path is, atomically: a uniquely named
// temporary file in the same directory is renamed over the state file.
func writeStateFile(path string, data []byte) error {
	temp := filepath.Join(filepath.Dir(path), randomHex()+".tmp")
	if err := os.WriteFile(temp, data, 0o666); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("Cannot write the converted state file '%s': %w", temp, err)
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf("Cannot replace the state file '%s' with the converted one: %w", path, err)
	}
	return nil
}

// migrateStateDocument converts the bytes of a state file to the keys of the
// current format, returning the new bytes and whether they differ from data.
func migrateStateDocument(data []byte) ([]byte, bool) {
	if !bytes.Contains(data, []byte(`"runtime"`)) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil || root == nil {
		return nil, false
	}
	packagesChanged := migrateStatePackages(root)
	rootChanged := renameOldKeys(root)
	if !packagesChanged && !rootChanged {
		return nil, false
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, false
	}
	return append(out, '\n'), true
}

func migrateStatePackages(root map[string]any) bool {
	packages, ok := root["packages"].([]any)
	if !ok {
		return false
	}
	changed := false
	for _, p := range packages {
		obj, ok := p.(map[string]any)
		if !ok {
			continue
		}
		if manifest, ok := obj["manifest"].(map[string]any); ok {
			if migrateManifest(manifest) {
				changed = true
			}
		}
	}
	return changed
}

func migrateManifest(manifest map[string]any) bool {
	variants, ok := manifest["variants"].(map[string]any)
	if !ok {
		return false
	}
	changed := false
	for _, v := range variants {
		entries, ok := v.([]any)
		if !ok {
			continue
		}
		for _, entry := range entries {
			if obj, ok := entry.(map[string]any); ok {
				if renameOldKeys(obj) {
					changed = true
				}
			}
		}
	}
	return changed
}

func renameOldKeys(obj map[string]any) bool {
	rt, hasRuntime := obj["runtime"]
	_, hasSide := obj["side"]
	oldPlatform, hasPlatform := obj["platform"]
	oldSide := false
	if hasPlatform {
		if s, ok := oldPlatform.(string); ok && (s == "server" || s == "client") {
			oldSide = true
		}
	}
	if !hasRuntime && !(oldSide && !hasSide) {
		return false
	}
	changed := false
	if !hasSide && hasPlatform && (hasRuntime || oldSide) {
		obj["side"] = oldPlatform
		delete(obj, "platform")
		changed = true
	}
	if hasRuntime {
		if _, nowHasPlatform := obj["platform"]; !nowHasPlatform {
			obj["platform"] = rt
		}
		delete(obj, "runtime")
		changed = true
	}
	return changed
}
