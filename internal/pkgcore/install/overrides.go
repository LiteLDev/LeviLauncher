package install

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
	"github.com/liteldev/LeviLauncher/internal/pkgcore/txn"
)

// OverridesDirectory is <root>/.lip/overrides, where the copies of the
// files that packages overrode are kept, each named by the SHA-256 of its
// content.
func OverridesDirectory(root string) string {
	return filepath.Join(root, pkgmodel.MetaDir, pkgmodel.OverridesDir)
}

// saveOverrideBackup saves a copy of the file at full, which the package
// being installed overrides, as <root>/.lip/overrides/<sha256> (written to a
// temporary file, then renamed), and returns the override to record. The
// copy is made outside the transaction: copies no package refers to are
// removed when an operation completes (pkgfile.PruneOverrides).
func saveOverrideBackup(root, target, full, owner string) (pkgmodel.FileOverride, error) {
	data, err := os.ReadFile(full)
	if err != nil {
		return pkgmodel.FileOverride{}, err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	executable := false
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(full); err == nil {
			executable = info.Mode().Perm()&0o100 != 0
		}
	}
	dir := OverridesDirectory(root)
	backup := filepath.Join(dir, hash)
	if existing, err := os.ReadFile(backup); err != nil || !bytes.Equal(existing, data) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return pkgmodel.FileOverride{}, err
		}
		var nonce [8]byte
		_, _ = rand.Read(nonce[:])
		tmp := filepath.Join(dir, "."+hash+"."+hex.EncodeToString(nonce[:])+".tmp")
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			_ = os.Remove(tmp)
			return pkgmodel.FileOverride{}, err
		}
		if err := os.Rename(tmp, backup); err != nil {
			_ = os.Remove(tmp)
			return pkgmodel.FileOverride{}, err
		}
	}
	return pkgmodel.FileOverride{Path: target, Owner: owner, Backup: hash, Executable: executable}, nil
}

// restoreOverride writes the saved copy of an overridden file back through
// the transaction, with its executable bit off Windows; when the copy is
// missing, the overriding file is deleted instead.
func restoreOverride(tx *txn.Transaction, root string, s *RestoreFileStep) error {
	f, err := os.Open(filepath.Join(OverridesDirectory(root), s.Backup))
	if errors.Is(err, fs.ErrNotExist) {
		if fileExists(s.FullPath) {
			return tx.DeleteFile(s.FullPath)
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if err := tx.WriteFile(s.FullPath, f); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		mode := os.FileMode(0o644)
		if s.Executable {
			mode = 0o755
		}
		return os.Chmod(s.FullPath, mode)
	}
	return nil
}
