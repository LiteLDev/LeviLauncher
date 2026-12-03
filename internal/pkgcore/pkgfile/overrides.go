package pkgfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// PruneOverrides deletes the files of <root>/.lip/overrides that no package
// of the state file refers to, and the directory once it is empty. It is
// best effort and returns what could not be deleted.
func PruneOverrides(root string, lf *pkgmodel.LockFile) []error {
	dir := filepath.Join(root, pkgmodel.MetaDir, pkgmodel.OverridesDir)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return []error{fmt.Errorf("Cannot clean the copies of overridden files in '%s': %w", dir, err)}
	}
	referenced := map[string]bool{}
	if lf != nil {
		for _, p := range lf.Packages {
			for _, o := range p.Overrides {
				referenced[strings.ToLower(o.Backup)] = true
			}
		}
	}
	var errs []error
	left := 0
	for _, entry := range entries {
		if entry.IsDir() || referenced[strings.ToLower(entry.Name())] {
			left++
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := os.Remove(path); err != nil {
			left++
			errs = append(errs, fmt.Errorf("Cannot delete the copy of an overridden file '%s': %w", path, err))
		}
	}
	if left == 0 {
		if err := os.Remove(dir); err != nil && !os.IsNotExist(err) {
			errs = append(errs, fmt.Errorf("Cannot delete '%s': %w", dir, err))
		}
	}
	return errs
}
