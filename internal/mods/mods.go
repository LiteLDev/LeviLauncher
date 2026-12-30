package mods

import (
	"archive/zip"
	"bytes"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/fsx"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

func GetMods(mcname string) (result []types.ModInfo) {
	name := strings.TrimSpace(mcname)
	if name == "" {
		return result
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return result
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	if !utils.DirExists(modsDir) {
		_ = os.MkdirAll(modsDir, 0755)
	}
	modDirs := utils.GetDirNames(modsDir)
	for _, modDir := range modDirs {
		// An import or a replacement in progress stages its files here.
		if fsx.IsTempName(modDir) {
			continue
		}
		jsonfile := filepath.Join(modsDir, modDir, "manifest.json")
		jsonClosed := jsonfile + ".close"
		var manifestPath string
		if utils.FileExists(jsonfile) {
			manifestPath = jsonfile
		} else if utils.FileExists(jsonClosed) {
			manifestPath = jsonClosed
		} else {
			continue
		}
		var ManifestJson types.ModManifestJson
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			continue
		}
		if err = json.Unmarshal(utils.JsonCompatBytes(data), &ManifestJson); err != nil {
			continue
		}
		var modinfo types.ModInfo
		modinfo.Name = ManifestJson.Name
		modinfo.Entry = ManifestJson.Entry
		modinfo.Version = ManifestJson.Version
		modinfo.Type = ManifestJson.Type
		modinfo.Author = ManifestJson.Author
		modinfo.Folder = modDir
		modinfo.Enabled = manifestPath == jsonfile && !utils.FileExists(jsonClosed)
		result = append(result, modinfo)
	}
	return result
}

func HasNamedMod(mcname string, targetName string) bool {
	name := strings.TrimSpace(mcname)
	if name == "" || strings.TrimSpace(targetName) == "" {
		return false
	}

	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return false
	}

	modsDir := filepath.Join(vroot, name, "mods")
	if !utils.DirExists(modsDir) {
		_ = os.MkdirAll(modsDir, 0o755)
	}

	for _, modDir := range utils.GetDirNames(modsDir) {
		manifestPath := filepath.Join(modsDir, modDir, "manifest.json")
		disabledManifestPath := manifestPath + ".close"
		switch {
		case utils.FileExists(manifestPath):
		case utils.FileExists(disabledManifestPath):
			manifestPath = disabledManifestPath
		default:
			continue
		}

		data, err := os.ReadFile(manifestPath)
		if err != nil {
			continue
		}

		var manifest types.ModManifestJson
		if err := json.Unmarshal(utils.JsonCompatBytes(data), &manifest); err != nil {
			continue
		}
		if strings.EqualFold(manifest.Name, targetName) {
			return true
		}
	}

	return false
}

func DeleteMod(mcname string, modFolder string) string {
	name := strings.TrimSpace(mcname)
	mod := strings.TrimSpace(modFolder)
	if name == "" || mod == "" {
		return "ERR_INVALID_NAME"
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	target := filepath.Join(modsDir, mod)
	absTarget, _ := filepath.Abs(target)
	absMods, _ := filepath.Abs(modsDir)
	lowT := strings.ToLower(absTarget)
	lowM := strings.ToLower(absMods)
	if lowT != lowM && !strings.HasPrefix(lowT, lowM+string(os.PathSeparator)) {
		return "ERR_INVALID_PACKAGE"
	}
	if !utils.DirExists(target) {
		return "ERR_INVALID_PACKAGE"
	}
	if err := os.RemoveAll(target); err != nil {
		return "ERR_WRITE_FILE"
	}
	return ""
}

func DisableMod(mcname string, modFolder string) string {
	name := strings.TrimSpace(mcname)
	mod := strings.TrimSpace(modFolder)
	if name == "" || mod == "" {
		return "ERR_INVALID_NAME"
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	targetRoot := filepath.Join(modsDir, mod)
	absTarget, _ := filepath.Abs(targetRoot)
	absMods, _ := filepath.Abs(modsDir)
	lowT := strings.ToLower(absTarget)
	lowM := strings.ToLower(absMods)
	if lowT != lowM && !strings.HasPrefix(lowT, lowM+string(os.PathSeparator)) {
		return "ERR_INVALID_PACKAGE"
	}
	if !utils.DirExists(targetRoot) {
		return "ERR_INVALID_PACKAGE"
	}
	mfile := filepath.Join(targetRoot, "manifest.json")
	closed := mfile + ".close"
	if utils.FileExists(closed) {
		return ""
	}
	if !utils.FileExists(mfile) {
		return "ERR_INVALID_PACKAGE"
	}
	if err := os.Rename(mfile, closed); err != nil {
		return "ERR_WRITE_FILE"
	}
	return ""
}

func EnableMod(mcname string, modFolder string) string {
	name := strings.TrimSpace(mcname)
	mod := strings.TrimSpace(modFolder)
	if name == "" || mod == "" {
		return "ERR_INVALID_NAME"
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	targetRoot := filepath.Join(modsDir, mod)
	absTarget, _ := filepath.Abs(targetRoot)
	absMods, _ := filepath.Abs(modsDir)
	lowT := strings.ToLower(absTarget)
	lowM := strings.ToLower(absMods)
	if lowT != lowM && !strings.HasPrefix(lowT, lowM+string(os.PathSeparator)) {
		return "ERR_INVALID_PACKAGE"
	}
	if !utils.DirExists(targetRoot) {
		return "ERR_INVALID_PACKAGE"
	}
	mfile := filepath.Join(targetRoot, "manifest.json")
	closed := mfile + ".close"
	if utils.FileExists(mfile) && !utils.FileExists(closed) {
		return ""
	}
	if !utils.FileExists(closed) {
		return "ERR_INVALID_PACKAGE"
	}
	if err := os.Rename(closed, mfile); err != nil {
		return "ERR_WRITE_FILE"
	}
	return ""
}

func IsModEnabled(mcname string, modFolder string) bool {
	name := strings.TrimSpace(mcname)
	mod := strings.TrimSpace(modFolder)
	if name == "" || mod == "" {
		return false
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return false
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	targetRoot := filepath.Join(modsDir, mod)
	absTarget, _ := filepath.Abs(targetRoot)
	absMods, _ := filepath.Abs(modsDir)
	lowT := strings.ToLower(absTarget)
	lowM := strings.ToLower(absMods)
	if lowT != lowM && !strings.HasPrefix(lowT, lowM+string(os.PathSeparator)) {
		return false
	}
	if !utils.DirExists(targetRoot) {
		return false
	}
	mfile := filepath.Join(targetRoot, "manifest.json")
	if utils.FileExists(mfile + ".close") {
		return false
	}
	return utils.FileExists(mfile)
}

func UpdateModManifest(mcname string, modFolder string, modName string, version string, modType string, entry string, author string) string {
	name := strings.TrimSpace(mcname)
	mod := strings.TrimSpace(modFolder)
	if name == "" || mod == "" || strings.TrimSpace(modName) == "" {
		return "ERR_INVALID_NAME"
	}
	if mod == "." || strings.ContainsAny(mod, `/\`) {
		return "ERR_INVALID_NAME"
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	targetRoot := filepath.Join(modsDir, mod)
	absTarget, _ := filepath.Abs(targetRoot)
	absMods, _ := filepath.Abs(modsDir)
	lowT := strings.ToLower(absTarget)
	lowM := strings.ToLower(absMods)
	if lowT != lowM && !strings.HasPrefix(lowT, lowM+string(os.PathSeparator)) {
		return "ERR_INVALID_PACKAGE"
	}
	if !utils.DirExists(targetRoot) {
		return "ERR_INVALID_PACKAGE"
	}

	manifestPath := filepath.Join(targetRoot, "manifest.json")
	closedPath := manifestPath + ".close"
	manifestExists := utils.FileExists(manifestPath)
	closedExists := utils.FileExists(closedPath)
	if !manifestExists && !closedExists {
		return "ERR_MANIFEST_NOT_FOUND"
	}

	readPath := manifestPath
	if !manifestExists {
		readPath = closedPath
	}
	data, err := os.ReadFile(readPath)
	if err != nil {
		return "ERR_INVALID_PACKAGE"
	}

	manifest := map[string]interface{}{}
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(utils.JsonCompatBytes(data), &manifest); err != nil {
			return "ERR_INVALID_PACKAGE"
		}
	}

	manifest["name"] = strings.TrimSpace(modName)
	manifest["version"] = strings.TrimSpace(version)
	manifest["type"] = strings.TrimSpace(modType)
	manifest["entry"] = strings.TrimSpace(entry)
	if strings.TrimSpace(author) == "" {
		delete(manifest, "author")
	} else {
		manifest["author"] = strings.TrimSpace(author)
	}

	mbytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "ERR_WRITE_FILE"
	}

	targetPaths := []string{}
	if manifestExists {
		targetPaths = append(targetPaths, manifestPath)
	}
	if closedExists {
		targetPaths = append(targetPaths, closedPath)
	}
	for _, path := range targetPaths {
		if er := fsx.WriteFileAtomic(path, mbytes, 0o644); er != nil {
			return "ERR_WRITE_FILE"
		}
	}
	return ""
}

func ImportZipToMods(mcname string, data []byte, overwrite bool) string {
	name := strings.TrimSpace(mcname)
	if name == "" {
		return "ERR_INVALID_NAME"
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	if !utils.DirExists(modsDir) {
		if er := os.MkdirAll(modsDir, 0755); er != nil {
			return "ERR_CREATE_TARGET_DIR"
		}
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "ERR_OPEN_ZIP"
	}

	manifestDir, manifest, errCode := validateModArchive(zr)
	if errCode != "" {
		return errCode
	}
	modFolderName := strings.TrimSpace(manifest.Name)
	if manifestDir != "" {
		modFolderName = path.Base(manifestDir)
	}
	targetRoot := filepath.Join(modsDir, modFolderName)
	if utils.DirExists(targetRoot) {
		if !overwrite {
			return "ERR_DUPLICATE_FOLDER"
		}
	}

	stagingRoot, err := fsx.MkdirTemp(modsDir, modFolderName)
	if err != nil {
		return "ERR_CREATE_TARGET_DIR"
	}
	defer os.RemoveAll(stagingRoot)

	for _, f := range zr.File {
		relInDir, selected, valid := modArchiveRelativePath(f.Name, manifestDir)
		if !valid {
			return "ERR_INVALID_PACKAGE"
		}
		if !selected || relInDir == "" {
			continue
		}
		target := filepath.Join(stagingRoot, filepath.FromSlash(relInDir))
		if f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/") {
			if err := os.MkdirAll(target, 0755); err != nil {
				return "ERR_CREATE_TARGET_DIR"
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return "ERR_INVALID_PACKAGE"
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return "ERR_CREATE_TARGET_DIR"
		}
		rc, err := f.Open()
		if err != nil {
			return "ERR_READ_ZIP_ENTRY"
		}
		out, er := os.Create(target)
		if er != nil {
			_ = rc.Close()
			return "ERR_WRITE_FILE"
		}
		_, copyErr := io.Copy(out, rc)
		closeOutErr := out.Close()
		closeReadErr := rc.Close()
		if copyErr != nil || closeOutErr != nil {
			return "ERR_WRITE_FILE"
		}
		if closeReadErr != nil {
			return "ERR_READ_ZIP_ENTRY"
		}
	}

	return replaceImportedMod(stagingRoot, targetRoot, overwrite)
}

// ValidateModArchive checks that an archive is a mod package: it has a
// complete mod manifest whose entry file it holds. It returns the manifest's
// directory in the archive and the manifest, or an error code.
func ValidateModArchive(zr *zip.Reader) (string, types.ModManifestJson, string) {
	return validateModArchive(zr)
}

// ArchiveLooksLikeMod reports whether any manifest.json in an archive is a
// mod manifest, complete or not: it sets entry or type at its top level,
// which a resource or behavior pack manifest never does.
func ArchiveLooksLikeMod(zr *zip.Reader) bool {
	for _, file := range zr.File {
		normalized, valid := normalizeModArchivePath(file.Name)
		if !valid || normalized == "" || file.FileInfo().IsDir() {
			continue
		}
		if !strings.EqualFold(path.Base(normalized), "manifest.json") {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			continue
		}
		content, readErr := io.ReadAll(io.LimitReader(rc, maxModManifestSize+1))
		_ = rc.Close()
		if readErr != nil || len(content) > maxModManifestSize {
			continue
		}
		var candidate types.ModManifestJson
		if err := json.Unmarshal(utils.JsonCompatBytes(content), &candidate); err != nil {
			continue
		}
		if strings.TrimSpace(candidate.Entry) != "" || strings.TrimSpace(candidate.Type) != "" {
			return true
		}
	}
	return false
}

// maxModManifestSize caps how much of each manifest.json is read while
// looking for the mod manifest.
const maxModManifestSize = 1 << 20

func validateModArchive(zr *zip.Reader) (string, types.ModManifestJson, string) {
	manifestDir := ""
	var manifest types.ModManifestJson
	manifestFound := false
	chosen := false
	chosenDepth := 0
	brokenDepth := -1
	var entryPath string

	// An archive may bundle resource or behavior packs that ship their own
	// manifest.json alongside the mod manifest. Consider every manifest.json
	// and pick the shallowest one that is a complete mod manifest; ties keep
	// zip order. A manifest that looks like a mod manifest (it sets entry or
	// type) but is incomplete is not skipped: if it is shallower than the pick,
	// the import fails instead of silently installing a nested mod.
	for _, file := range zr.File {
		normalized, valid := normalizeModArchivePath(file.Name)
		if !valid {
			return "", manifest, "ERR_INVALID_PACKAGE"
		}
		if normalized == "" || file.FileInfo().IsDir() || strings.HasSuffix(file.Name, "/") {
			continue
		}
		if !strings.EqualFold(path.Base(normalized), "manifest.json") {
			continue
		}

		manifestFound = true
		dir := path.Dir(normalized)
		if dir == "." {
			dir = ""
		}
		depth := strings.Count(normalized, "/")
		if chosen && depth >= chosenDepth {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return "", manifest, "ERR_READ_ZIP_ENTRY"
		}
		content, readErr := io.ReadAll(io.LimitReader(rc, maxModManifestSize+1))
		closeErr := rc.Close()
		if readErr != nil || closeErr != nil {
			return "", manifest, "ERR_READ_ZIP_ENTRY"
		}
		if len(content) > maxModManifestSize {
			continue
		}
		var candidate types.ModManifestJson
		if err := json.Unmarshal(utils.JsonCompatBytes(content), &candidate); err != nil {
			continue
		}
		if strings.TrimSpace(candidate.Name) == "" ||
			strings.TrimSpace(candidate.Entry) == "" ||
			strings.TrimSpace(candidate.Version) == "" ||
			strings.TrimSpace(candidate.Type) == "" {
			if strings.TrimSpace(candidate.Entry) != "" || strings.TrimSpace(candidate.Type) != "" {
				if brokenDepth < 0 || depth < brokenDepth {
					brokenDepth = depth
				}
			}
			continue
		}
		candidateEntry, valid := normalizeModArchivePath(candidate.Entry)
		if !valid || candidateEntry == "" {
			if brokenDepth < 0 || depth < brokenDepth {
				brokenDepth = depth
			}
			continue
		}
		chosen = true
		chosenDepth = depth
		manifestDir = dir
		manifest = candidate
		entryPath = candidateEntry
	}

	if !manifestFound {
		return "", manifest, "ERR_MANIFEST_NOT_FOUND"
	}
	if !chosen || (brokenDepth >= 0 && brokenDepth < chosenDepth) {
		return "", manifest, "ERR_INVALID_MANIFEST"
	}
	if manifestDir == "" && !isSafeModFolderName(manifest.Name) {
		return "", manifest, "ERR_INVALID_MANIFEST"
	}

	manifestCount := 0
	entryFound := false
	for _, file := range zr.File {
		relative, selected, valid := modArchiveRelativePath(file.Name, manifestDir)
		if !valid {
			return "", manifest, "ERR_INVALID_PACKAGE"
		}
		if !selected || file.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(strings.TrimRight(relative, ". "), "manifest.json") {
			manifestCount++
			if manifestCount > 1 {
				return "", manifest, "ERR_INVALID_MANIFEST"
			}
		}
		if strings.EqualFold(relative, entryPath) {
			entryFound = true
		}
	}
	if entryFound {
		return manifestDir, manifest, ""
	}
	return "", manifest, "ERR_MANIFEST_ENTRY_NOT_FOUND"
}

func normalizeModArchivePath(value string) (string, bool) {
	normalized := strings.ReplaceAll(strings.TrimSpace(value), `\`, "/")
	normalized = strings.TrimPrefix(normalized, "./")
	if normalized == "" {
		return "", true
	}
	if strings.HasPrefix(normalized, "/") || strings.Contains(normalized, ":") {
		return "", false
	}
	cleaned := path.Clean(normalized)
	if cleaned == "." {
		return "", true
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

func modArchiveRelativePath(name string, manifestDir string) (string, bool, bool) {
	normalized, valid := normalizeModArchivePath(name)
	if !valid {
		return "", false, false
	}
	if manifestDir == "" {
		return normalized, true, true
	}
	if normalized == manifestDir {
		return "", true, true
	}
	prefix := manifestDir + "/"
	if !strings.HasPrefix(normalized, prefix) {
		return "", false, true
	}
	return strings.TrimPrefix(normalized, prefix), true, true
}

// ModDir returns the directory of an installed mod of an instance, and false
// when the instance or the folder is not a name of one that is there.
func ModDir(instance string, folder string) (string, bool) {
	name := strings.TrimSpace(instance)
	if !isSafeModFolderName(name) || !isSafeModFolderName(folder) || fsx.IsTempName(folder) {
		return "", false
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "", false
	}
	dir := filepath.Join(vroot, name, "mods", folder)
	if !utils.DirExists(dir) {
		return "", false
	}
	return dir, true
}

func isSafeModFolderName(name string) bool {
	trimmed := strings.TrimSpace(name)
	return trimmed != "" &&
		trimmed != "." &&
		trimmed != ".." &&
		!strings.ContainsAny(trimmed, `/\:`)
}

func replaceImportedMod(stagingRoot string, targetRoot string, overwrite bool) string {
	if !utils.DirExists(targetRoot) {
		if err := os.Rename(stagingRoot, targetRoot); err != nil {
			return "ERR_WRITE_FILE"
		}
		return ""
	}
	if !overwrite {
		return "ERR_DUPLICATE_FOLDER"
	}

	backupRoot, err := fsx.MkdirTemp(filepath.Dir(targetRoot), filepath.Base(targetRoot))
	if err != nil {
		return "ERR_WRITE_FILE"
	}
	if err := os.Remove(backupRoot); err != nil {
		return "ERR_WRITE_FILE"
	}
	if err := os.Rename(targetRoot, backupRoot); err != nil {
		return "ERR_WRITE_FILE"
	}
	if err := os.Rename(stagingRoot, targetRoot); err != nil {
		if rollbackErr := os.Rename(backupRoot, targetRoot); rollbackErr != nil {
			log.Printf(
				"mods: failed to roll back import for %s: import error: %v; rollback error: %v",
				targetRoot,
				err,
				rollbackErr,
			)
		}
		return "ERR_WRITE_FILE"
	}
	if err := os.RemoveAll(backupRoot); err != nil {
		log.Printf("mods: imported %s but failed to remove backup %s: %v", targetRoot, backupRoot, err)
	}
	return ""
}

func ImportDllToMods(mcname string, dllFileName string, data []byte, modName string, modType string, version string, overwrite bool) string {
	return ImportDllToModsWithManifest(mcname, dllFileName, data, types.ModManifestJson{Name: modName, Type: modType, Version: version}, overwrite)
}

// ImportDllToModsWithManifest adds a single .dll as a mod whose manifest the
// user filled in. The entry is always the .dll file name; a blank name, type
// or version takes the file name, preload-native and 0.0.0.
func ImportDllToModsWithManifest(mcname string, dllFileName string, data []byte, manifest types.ModManifestJson, overwrite bool) string {
	name := strings.TrimSpace(mcname)
	if name == "" {
		return "ERR_INVALID_NAME"
	}
	vroot, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vroot) == "" {
		return "ERR_ACCESS_VERSIONS_DIR"
	}
	root := filepath.Join(vroot, name)
	modsDir := filepath.Join(root, "mods")
	if !utils.DirExists(modsDir) {
		if er := os.MkdirAll(modsDir, 0755); er != nil {
			return "ERR_CREATE_TARGET_DIR"
		}
	}
	base := strings.TrimSuffix(filepath.Base(strings.TrimSpace(dllFileName)), filepath.Ext(dllFileName))
	finalName := strings.TrimSpace(manifest.Name)
	if finalName == "" {
		finalName = base
	}
	// The name is one folder under mods: never a path that leaves it.
	if !isSafeModFolderName(finalName) {
		return "ERR_INVALID_NAME"
	}
	modType := strings.TrimSpace(manifest.Type)
	if modType == "" {
		modType = "preload-native"
	}
	version := strings.TrimSpace(manifest.Version)
	if version == "" {
		version = "0.0.0"
	}
	targetRoot := filepath.Join(modsDir, finalName)
	if utils.DirExists(targetRoot) {
		if !overwrite {
			return "ERR_DUPLICATE_FOLDER"
		}
	}
	if err := os.MkdirAll(targetRoot, 0755); err != nil {
		return "ERR_CREATE_TARGET_DIR"
	}
	dllTarget := filepath.Join(targetRoot, filepath.Base(dllFileName))
	if er := fsx.WriteFileAtomic(dllTarget, data, 0o644); er != nil {
		return "ERR_WRITE_FILE"
	}

	written := types.ModManifestJson{
		Name:    finalName,
		Entry:   filepath.Base(dllFileName),
		Version: version,
		Type:    modType,
		Author:  strings.TrimSpace(manifest.Author),
	}
	mbytes, _ := json.MarshalIndent(written, "", "  ")
	mpath := filepath.Join(targetRoot, "manifest.json")
	if me := fsx.WriteFileAtomic(mpath, mbytes, 0o644); me != nil {
		return "ERR_WRITE_FILE"
	}
	return ""
}
