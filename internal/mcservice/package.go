package mcservice

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/liteldev/LeviLauncher/internal/apppath"
	"github.com/liteldev/LeviLauncher/internal/modindex"
	"github.com/liteldev/LeviLauncher/internal/mods"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
	"github.com/liteldev/LeviLauncher/internal/types"
	"github.com/liteldev/LeviLauncher/internal/utils"
)

var pkgIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// curseForgeIdentifierPattern is a package of CurseForge:
// curseforge.com/<project id>, whose packages the package engine defines
// from the files of the project.
var curseForgeIdentifierPattern = regexp.MustCompile(`(?i)^curseforge\.com/[1-9][0-9]*$`)

// leviLaminaPackageID is LeviLamina's package id.
const leviLaminaPackageID = "github.com/LiteLDev/LeviLamina"

// pkgClientVariant is the variant that conventionally holds the client
// build of a package (the label "client" of a tooth.json, which the
// tooth.json migration keeps as the variant name). It is what a request without a
// variant asks for when the catalogue cannot say which variant has a client
// entry (see choosePackageVariant), falling back to the variant "" when the package
// engine finds no package for it. Installed packages are matched by package id,
// whatever their variant.
const pkgClientVariant = "client"

const packageQueryTimeout = 10 * time.Second

// Package operations and queries; replaced in tests.
var (
	pkgListPackageStates = pkgmgr.ListPackageStates
	pkgInstallPackages   = pkgmgr.InstallPackages
	pkgUpdatePackages    = pkgmgr.UpdatePackages
	pkgPlanPackages      = pkgmgr.PlanPackages
	pkgUninstallPackages = pkgmgr.UninstallPackages
	pkgResolveTargetDir  = resolvePackageTargetDir
	// pkgFetchDetail fetches a package's catalogue detail (levimc.org/api/v5/mods).
	pkgFetchDetail = func(ctx context.Context, packageID string) (*modindex.Detail, error) {
		return modindex.NewClient().FetchDetail(ctx, packageID)
	}
)

type packageIdentifierParts struct {
	base    string
	variant string
	// named is set when the identifier names a variant: "#<variant>", or
	// "#" alone for the variant "".
	named bool
}

// packageRequest is what the launcher asks the package engine for a frontend identifier
// ("owner/repo", "github.com/owner/repo", optionally with "#variant"). The
// identity encoding is the package engine's: "<id>#" (or "<id>") is the variant "",
// "<id>#<v>" the variant v. An identifier without "#" names no variant: an
// install picks one with choosePackageVariant (rule A2 over the catalogue).
type packageRequest struct {
	// identifier is the normalized frontend identifier: "owner/repo", with
	// "#variant" when it names a variant other than "".
	identifier string
	// packageID is "github.com/owner/repo".
	packageID string
	// variant is the variant named, "" for the default variant or none.
	variant string
	// named is set when the identifier names a variant ("#" included).
	named bool
	// requestRef is the source of a new install of a named variant: the
	// package id, with "#variant" for a variant other than "". For a
	// request without a variant it is the bare package id until an install
	// chooses the variant.
	requestRef string
}

type packageInstallStateRequest struct {
	Identifier        string
	IdentifierKey     string
	pkg               packageRequest
	preparedBaseState types.PackageInstallState
}

func normalizePackageIdentifier(identifier string) string {
	return strings.TrimSpace(identifier)
}

func canonicalizePackageIdentifier(identifier string) packageIdentifierParts {
	normalized := normalizePackageIdentifier(identifier)
	if normalized == "" {
		return packageIdentifierParts{}
	}

	variant := ""
	named := false
	if idx := strings.Index(normalized, "#"); idx >= 0 {
		named = true
		variant = strings.TrimSpace(normalized[idx+1:])
		normalized = strings.TrimSpace(normalized[:idx])
	}
	// A version suffix ("@1.2.3") is not part of the identifier.
	if idx := strings.Index(variant, "@"); idx >= 0 {
		variant = strings.TrimSpace(variant[:idx])
	} else if idx := strings.Index(normalized, "@"); idx >= 0 {
		normalized = strings.TrimSpace(normalized[:idx])
	}
	lowerNormalized := strings.ToLower(normalized)
	if strings.HasPrefix(lowerNormalized, "https://") {
		normalized = normalized[len("https://"):]
	} else if strings.HasPrefix(lowerNormalized, "http://") {
		normalized = normalized[len("http://"):]
	}
	normalized = strings.Trim(normalized, "/")
	if normalized == "" {
		return packageIdentifierParts{}
	}

	parts := strings.FieldsFunc(normalized, func(r rune) bool { return r == '/' })
	if strings.HasPrefix(strings.ToLower(normalized), "levimc.internal/") {
		if len(parts) != 3 || strings.Join(parts, "/") != normalized || contentPackageType(normalized) == "" {
			return packageIdentifierParts{}
		}
		return packageIdentifierParts{base: normalized, variant: variant, named: named}
	}
	if len(parts) == 2 {
		return packageIdentifierParts{base: strings.Join(parts, "/"), variant: variant, named: named}
	}
	if len(parts) == 3 && strings.EqualFold(parts[0], "github.com") {
		return packageIdentifierParts{base: fmt.Sprintf("%s/%s", parts[1], parts[2]), variant: variant, named: named}
	}

	return packageIdentifierParts{}
}

// buildPackageRequest maps a frontend identifier to package it
// names: "#<variant>" names that variant, "#" alone the variant "", and an
// identifier without "#" no variant (an install chooses one).
func buildPackageRequest(identifier string) (packageRequest, bool) {
	parts := canonicalizePackageIdentifier(identifier)
	if curseForgeIdentifierPattern.MatchString(parts.base) {
		// Its packages have only the variant "".
		id := "curseforge.com/" + parts.base[len("curseforge.com/"):]
		return packageRequest{identifier: id, packageID: id, requestRef: id, named: true}, parts.variant == ""
	}
	if isContentPackageID(parts.base) {
		// A content package of levimc.internal is named by its full id; it
		// has only the variant "".
		return packageRequest{identifier: parts.base, packageID: parts.base, requestRef: parts.base, named: true},
			parts.variant == ""
	}
	if !pkgIdentifierPattern.MatchString(parts.base) || strings.HasPrefix(strings.ToLower(parts.base), "curseforge.com/") {
		return packageRequest{}, false
	}
	req := packageRequest{
		identifier: parts.base,
		packageID:  "github.com/" + parts.base,
		variant:    parts.variant,
		named:      parts.named,
	}
	req.requestRef = req.packageID
	if parts.variant != "" {
		req.identifier += "#" + parts.variant
		req.requestRef += "#" + parts.variant
	}
	return req, true
}

// choosePackageVariant is the variant a request without one installs: rule A2
// of the catalogue (the variant "client", else "", else the first by name,
// among those with an entry for the client on this platform) over the
// package's catalogue detail, for version (or the newest version that has
// such a variant). ok is false when the catalogue cannot say (it is
// unreachable or does not list the package); a package listed without such
// a variant gets "" (the package engine then reports what is missing). d is
// the detail read (nil when ok is false).
func choosePackageVariant(ctx context.Context, packageID, version string) (variant string, d *modindex.Detail, ok bool) {
	d, err := pkgFetchDetail(ctx, packageID)
	if err != nil {
		log.Printf("choosePackageVariant: no catalogue detail for %s: %v", packageID, err)
		return "", nil, false
	}
	if v, found := modindex.ChooseVariant(d, version, modindex.TargetSide, modindex.TargetPlatform); found {
		return v, d, true
	}
	log.Printf("choosePackageVariant: %s %s has no variant for %s on %s", packageID, version, modindex.TargetSide, modindex.TargetPlatform)
	return "", d, true
}

// pkgInstallRef is the identity to ask the package engine for, for a variant
// of the catalogue (d, nil when it could not be read) at version: a
// tooth.json release keeps its client build in its legacy client variant
// ("client", "client_<y>"; the catalogue folds them, see
// modindex.InstallVariant), so that is asked for, and orNoLabel lets
// pkgRunSwitching fall back to the variant when the release has no such
// label.
func contentPackageType(id string) string {
	lower := strings.ToLower(id)
	rest, ok := strings.CutPrefix(lower, "levimc.internal/")
	if !ok {
		return ""
	}
	typ, key, ok := strings.Cut(rest, "/")
	if !ok || key == "" || strings.Contains(key, "/") {
		return ""
	}
	switch typ {
	case "mcmod", "mcpack", "mcaddon", "mcworld":
		return typ
	}
	return ""
}

func isContentPackageID(id string) bool {
	return contentPackageType(id) != ""
}

func pkgInstallRef(d *modindex.Detail, packageID, version, variant string) (ref string, orNoLabel bool) {
	request, fallback := modindex.InstallVariant(d, version, variant)
	return ids.Identity(packageID, request), fallback
}

// packageStateFor returns the installed package with req's package id,
// whatever its variant.
func packageStateFor(states map[string]pkgmgr.PackageInstallState, packageID string) (pkgmgr.PackageInstallState, bool) {
	state, ok := states[pkgmgr.PackageKey(packageID)]
	if !ok || !state.Installed {
		return pkgmgr.PackageInstallState{}, false
	}
	return state, true
}

// pkgInstalledFor returns the installed package that a request for packageID
// with variant changes: the installed variant of the package when the
// request names no variant (or client), otherwise only an installed package
// of that variant.
func pkgInstalledFor(states map[string]pkgmgr.PackageInstallState, packageID, variant string) (pkgmgr.PackageInstallState, bool) {
	state, ok := packageStateFor(states, packageID)
	if !ok || (variant != "" && !strings.EqualFold(state.Variant, variant)) {
		return pkgmgr.PackageInstallState{}, false
	}
	return state, true
}

// pkgOperationRef is the package argument for an operation on packageID with
// variant: the identity the workspace records when pkgInstalledFor finds an
// installed package (so an installed package is changed in place, whatever
// its variant), otherwise requestRef.
func pkgOperationRef(states map[string]pkgmgr.PackageInstallState, packageID, variant, requestRef string) string {
	if state, ok := pkgInstalledFor(states, packageID, variant); ok && strings.TrimSpace(state.Identity) != "" {
		return state.Identity
	}
	return requestRef
}

func withPackageVersion(packageRef, version string) string {
	return fmt.Sprintf("%s@%s", packageRef, version)
}

// pkgRoleCanonical is the variant a release read from a lip.toml has for a
// client variant ("client" -> "", "client_<y>" -> "<y>"), as the package
// engine's compatibility layer reads it; ok is false for other variants.
func pkgRoleCanonical(variant string) (string, bool) {
	if variant == pkgClientVariant {
		return "", true
	}
	if rest, ok := strings.CutPrefix(variant, pkgClientVariant+"_"); ok && ids.IsValidVariant(rest) {
		return rest, true
	}
	return "", false
}

// pkgSwitchedIdentity is the identity to request instead of packageRef (an
// identity without a version) when the package engine failed the request for pkg because
// the target release keeps its client build under the other identity (rule
// 5 of LeviLauncher's compatibility with tooth.json packages,
// internal/pkgcore/engine/compat_legacy_variants.go): "X#client" of a
// release read from a lip.toml is "X"; "X" over an installed lip.toml "X",
// of a release read from a tooth.json with a client label, is "X#client".
// orNoLabel also switches "X#client" to "X" for a tooth.json release
// without the label (for a request nothing named or installed). Otherwise
// "".
func pkgSwitchedIdentity(err error, pkg, packageRef string, orNoLabel bool) string {
	if err == nil || !strings.Contains(strings.ToLower(pkgmgr.ErrorMessage(err)), "'"+strings.ToLower(pkg)+"'") {
		return ""
	}
	id, variant, _ := strings.Cut(packageRef, "#")
	if canonical, ok := pkgRoleCanonical(variant); ok {
		if pkgmgr.IsClientVariantNotInPackageToml(err) || orNoLabel && pkgmgr.IsClientVariantNotInToothJSON(err) {
			return ids.Identity(id, canonical)
		}
		return ""
	}
	if pkgmgr.IsClientBuildInRoleVariant(err) {
		role := pkgClientVariant
		if variant != "" {
			role += "_" + variant
		}
		return ids.Identity(id, role)
	}
	return ""
}

// pkgUnpinnedLeviLamina is the LeviLamina ("<identity>@<version>") the
// operation (an update, or an install) of pkg without the LeviLamina pin
// (pinned, a "LeviLamina#client") would leave, when that is the pinned one
// or the bare identity read from a lip.toml (the build the pin clashed
// with); ok is false otherwise. It asks the package engine for a dry run
// (pkgPlanPackages); anything else, such as another tooth.json version,
// keeps the pin and its failure.
func pkgUnpinnedLeviLamina(ctx context.Context, targetDir string, update bool, pkg string,
	pinned pkgmgr.PackageInstallState) (string, bool) {
	planned, err := pkgPlanPackages(ctx, targetDir, update, []string{pkg})
	if err != nil {
		log.Printf("InstallPackage: dry run of %s without the LeviLamina pin failed: %s", pkg, pkgmgr.ErrorMessage(err))
		return "", false
	}
	for _, p := range planned {
		if pkgmgr.PackageKey(p.ID) != pkgmgr.PackageKey(leviLaminaPackageID) {
			continue
		}
		if (strings.EqualFold(p.Identity, pinned.Identity) && p.Version == strings.TrimSpace(pinned.InstalledVersion)) ||
			(p.Variant == "" && !p.FromToothJSON) {
			return withPackageVersion(p.Identity, p.Version), true
		}
		log.Printf("InstallPackage: without the pin, %s would change LeviLamina to %s %s; keeping the pin",
			pkg, p.Identity, p.Version)
		return "", false
	}
	return "", false
}

// pkgRunSwitching runs op for packageRef at version (with the other
// packages), and once more under pkgSwitchedIdentity when that names one;
// pkg is the package argument run last.
func pkgRunSwitching(ctx context.Context, caller string, op func(context.Context, string, []string) error,
	targetDir, packageRef, version string, others []string, orNoLabel bool) (pkg string, err error) {
	pkg = withPackageVersion(packageRef, version)
	err = op(ctx, targetDir, append([]string{pkg}, others...))
	if other := pkgSwitchedIdentity(err, pkg, packageRef, orNoLabel); other != "" {
		log.Printf("%s: the release keeps its client build in %s, not %s: %s", caller, other, packageRef, pkgmgr.ErrorMessage(err))
		pkg = withPackageVersion(other, version)
		err = op(ctx, targetDir, append([]string{pkg}, others...))
	}
	return pkg, err
}

// isPackageNoPackageFoundFor reports whether err is the package engine's failure to find a
// package for the package argument arg.
func isPackageNoPackageFoundFor(err error, arg string) bool {
	return pkgmgr.IsNoPackageFound(err) &&
		strings.Contains(strings.ToLower(pkgmgr.ErrorMessage(err)), "'"+strings.ToLower(arg)+"'")
}

func resolvePackageTargetDir(targetName string) (string, string) {
	if GetVersionMeta(targetName).PackageType == "uwp" {
		return "", "ERR_UWP_UNSUPPORTED_FEATURE"
	}
	vdir, err := apppath.InstancesDir()
	if err != nil || strings.TrimSpace(vdir) == "" {
		return "", "ERR_ACCESS_VERSIONS_DIR"
	}

	normalizedTargetName := strings.TrimSpace(targetName)
	if normalizedTargetName == "" {
		return "", "ERR_TARGET_NOT_FOUND"
	}

	targetDir := filepath.Join(vdir, normalizedTargetName)
	if !utils.DirExists(targetDir) {
		return "", "ERR_TARGET_NOT_FOUND"
	}

	return targetDir, ""
}

// queryPackageStates lists the installed packages of targetDir keyed by
// package id, with the package query timeout.
func queryPackageStates(ctx context.Context, targetDir string) (map[string]pkgmgr.PackageInstallState, error) {
	queryCtx, cancel := context.WithTimeout(ctx, packageQueryTimeout)
	defer cancel()
	return pkgListPackageStates(queryCtx, targetDir)
}

func buildPackageInstallStateRequest(identifier string, identifierKey string) packageInstallStateRequest {
	normalizedIdentifierKey := strings.TrimSpace(identifierKey)
	normalizedInput := normalizePackageIdentifier(identifier)
	if normalizedIdentifierKey == "" {
		normalizedIdentifierKey = normalizedInput
	}

	req := packageInstallStateRequest{
		Identifier:    normalizedInput,
		IdentifierKey: normalizedIdentifierKey,
		preparedBaseState: types.PackageInstallState{
			Identifier: normalizedInput,
		},
	}

	pkg, ok := buildPackageRequest(normalizedInput)
	if !ok {
		req.preparedBaseState.Error = "ERR_PKG_INVALID_IDENTIFIER"
		return req
	}

	req.pkg = pkg
	req.preparedBaseState.Identifier = pkg.identifier
	req.preparedBaseState.PackageRef = pkg.requestRef
	return req
}

func queryPackageInstallStates(
	ctx context.Context,
	targetName string,
	requests []packageInstallStateRequest,
) ([]types.PackageInstallStateEntry, error) {
	entries := make([]types.PackageInstallStateEntry, 0, len(requests))
	if len(requests) == 0 {
		return entries, nil
	}

	targetDir, errCode := pkgResolveTargetDir(targetName)
	if errCode != "" {
		for _, req := range requests {
			state := req.preparedBaseState
			state.Error = errCode
			entries = append(entries, types.PackageInstallStateEntry{
				IdentifierKey: req.IdentifierKey,
				State:         state,
			})
		}
		return entries, nil
	}

	statesByID, err := queryPackageStates(ctx, targetDir)
	var errorCode string
	if err != nil {
		errorCode = "ERR_PKG_QUERY_FAILED"
	}

	for _, req := range requests {
		state := req.preparedBaseState
		switch {
		case state.Error != "":
		case errorCode != "":
			state.Error = errorCode
		default:
			if matched, ok := packageStateFor(statesByID, req.pkg.packageID); ok {
				state.PackageRef = matched.Identity
				state.Installed = matched.Installed
				state.ExplicitInstalled = matched.ExplicitInstalled
				state.InstalledVersion = matched.InstalledVersion
				state.Folders = append([]string(nil), matched.Folders...)
				state.Name = matched.Name
				state.Logo = matched.Logo
				state.Description = matched.Description
				state.Tags = append([]string(nil), matched.Tags...)
				state.Content = packageContentDirs(matched.Content)
			}
		}

		entries = append(entries, types.PackageInstallStateEntry{
			IdentifierKey: req.IdentifierKey,
			State:         state,
		})
	}

	return entries, err
}

// isPackageAlreadyExplicitlyInstalledFor reports whether err is the package engine's refusal to
// install packageRef's package because it is already explicitly installed.
func isPackageAlreadyExplicitlyInstalledFor(err error, packageRef string) bool {
	if !pkgmgr.IsAlreadyExplicitlyInstalled(err) {
		return false
	}
	spec, ok := pkgmgr.ParsePackageSpec(packageRef)
	if !ok {
		return true
	}
	// The package engine quotes the identity ('<id>' or '<id>#<variant>').
	msg := strings.ToLower(pkgmgr.ErrorMessage(err))
	id := strings.ToLower(spec.ID)
	return strings.Contains(msg, "'"+id+"'") || strings.Contains(msg, "'"+id+"#")
}

func InstallPackage(ctx context.Context, targetName string, identifier string, version string) string {
	req, ok := buildPackageRequest(identifier)
	if !ok {
		return "ERR_PKG_INVALID_IDENTIFIER"
	}

	normalizedVersion := strings.TrimSpace(version)
	if normalizedVersion == "" {
		return "ERR_PKG_VERSION_REQUIRED"
	}

	targetDir, errCode := pkgResolveTargetDir(targetName)
	if errCode != "" {
		return errCode
	}

	states, stateQueryErr := queryPackageStates(ctx, targetDir)
	if stateQueryErr != nil {
		log.Printf("InstallPackage: failed to query install states for %s in %s: %v", req.identifier, targetName, stateQueryErr)
	}
	// The installed package this request changes in place: any installed
	// variant of the package for a request without a variant, else only the
	// variant named.
	// (A legacy client variant is the variant it is folded into: an
	// installed "X#client_lua" is the catalogue's "lua".)
	state, installed := packageStateFor(states, req.packageID)
	if installed && req.named && !modindex.SameVariant(state.Variant, req.variant) {
		state, installed = pkgmgr.PackageInstallState{}, false
	}

	ref, orNoLabel := req.requestRef, false
	switch {
	case installed && strings.TrimSpace(state.Identity) != "":
		ref = state.Identity
	case !req.named:
		// No variant named: the catalogue says which one has a client entry
		// for this platform. When it cannot, ask for the conventional
		// client variant, and for "" when the release has none.
		if variant, d, ok := choosePackageVariant(ctx, req.packageID, normalizedVersion); ok {
			ref, orNoLabel = pkgInstallRef(d, req.packageID, normalizedVersion, variant)
		} else {
			ref, orNoLabel = req.packageID+"#"+pkgClientVariant, true
		}
	default:
		// A variant of the catalogue (folded): a tooth.json release has its
		// client build in the legacy client variant.
		if _, legacy := modindex.LegacyClientBase(req.variant); !legacy && !strings.HasPrefix(strings.ToLower(req.packageID), "curseforge.com/") {
			d, err := pkgFetchDetail(ctx, req.packageID)
			if err != nil {
				log.Printf("InstallPackage: no catalogue detail for %s: %v", req.packageID, err)
				d = nil
			}
			ref, orNoLabel = pkgInstallRef(d, req.packageID, normalizedVersion, req.variant)
		}
	}

	var pin []string
	var pinState pkgmgr.PackageInstallState
	// Pin existing LeviLamina version to avoid dependency solver switching LL
	// or fetching a large set of LL candidates from wide ranges (e.g. 1.9.*).
	if pkgmgr.PackageKey(req.packageID) != pkgmgr.PackageKey(leviLaminaPackageID) {
		if llState, ok := packageStateFor(states, leviLaminaPackageID); ok && !llState.ExplicitInstalled {
			pinnedLLVersion := strings.TrimSpace(llState.InstalledVersion)
			if pinnedLLVersion != "" {
				pin = []string{withPackageVersion(llState.Identity, pinnedLLVersion)}
				pinState = llState
			}
		}
	}
	pkg := withPackageVersion(ref, normalizedVersion)
	// run runs op with the pin, under the identity of the target release
	// (pkgRunSwitching); and without the pin when the pinned
	// "LeviLamina#client" is a tooth.json build the package cannot have next
	// to the lip.toml LeviLamina it needs.
	run := func(op func(context.Context, string, []string) error, update bool) error {
		var err error
		pkg, err = pkgRunSwitching(ctx, "InstallPackage", op, targetDir, ref, normalizedVersion, pin, orNoLabel)
		if err != nil && len(pin) > 0 && pkgmgr.IsRoleBuildClash(err) {
			if planned, ok := pkgUnpinnedLeviLamina(ctx, targetDir, update, pkg, pinState); ok {
				// The retry requests the LeviLamina the dry run planned, so a tag
				// or an operation in between cannot make it another one.
				log.Printf("InstallPackage: %s cannot stay pinned for %s; using %s: %s", pin[0], pkg, planned,
					pkgmgr.ErrorMessage(err))
				err = op(ctx, targetDir, []string{pkg, planned})
			}
		}
		return err
	}

	if state.ExplicitInstalled {
		if err := run(pkgUpdatePackages, true); err != nil {
			log.Printf("InstallPackage: the package manager update failed for %s: %s", pkg, pkgmgr.ErrorMessage(err))
			return pkgmgr.ErrorResult("ERR_PKG_INSTALL_FAILED", err)
		}
		return ""
	}

	err := run(pkgInstallPackages, false)
	if err != nil {
		targetOnlyPkgs := []string{pkg}
		// If the pinned LeviLamina package is already installed and blocks install,
		// retry with target package only.
		if len(pin) > 0 && isPackageAlreadyExplicitlyInstalledFor(err, leviLaminaPackageID) {
			retryErr := pkgInstallPackages(ctx, targetDir, targetOnlyPkgs)
			if retryErr == nil {
				return ""
			}
			err = retryErr
		}

		// Any "already explicitly installed" conflict (including LL dependency)
		// should fallback to update target package only.
		if pkgmgr.IsAlreadyExplicitlyInstalled(err) {
			if updateErr := pkgUpdatePackages(ctx, targetDir, targetOnlyPkgs); updateErr != nil {
				log.Printf("InstallPackage: fallback update failed for %s: %s", pkg, pkgmgr.ErrorMessage(updateErr))
				return pkgmgr.ErrorResult("ERR_PKG_INSTALL_FAILED", updateErr)
			}
			return ""
		}

		log.Printf("InstallPackage: the package manager install failed for %s: %s", pkg, pkgmgr.ErrorMessage(err))
		return pkgmgr.ErrorResult("ERR_PKG_INSTALL_FAILED", err)
	}

	return ""
}

// uninstallPackageByID uninstalls the installed package with packageID
// (by its recorded identity), refusing one that is only a dependency, and
// reports ERR_PKG_DEMOTED_TO_DEPENDENCY when it stays installed as a
// dependency.
func uninstallPackageByID(ctx context.Context, caller, targetName, targetDir, packageID, requestRef string) string {
	states, preQueryErr := queryPackageStates(ctx, targetDir)
	if preQueryErr != nil {
		log.Printf("%s: failed to query package state for %s in %s: %v", caller, packageID, targetName, preQueryErr)
	}
	state, installed := packageStateFor(states, packageID)
	if installed && !state.ExplicitInstalled {
		return "ERR_PKG_REQUIRED_BY_DEPENDENTS"
	}
	packageRef := pkgOperationRef(states, packageID, "", requestRef)

	if err := pkgUninstallPackages(ctx, targetDir, []string{packageRef}, false); err != nil {
		log.Printf("%s: the package manager uninstall failed for %s: %s", caller, packageRef, pkgmgr.ErrorMessage(err))
		return pkgmgr.ErrorResult("ERR_PKG_UNINSTALL_FAILED", err)
	}

	postStates, postQueryErr := queryPackageStates(ctx, targetDir)
	if postQueryErr != nil {
		log.Printf("%s: post-uninstall query failed for %s in %s: %v", caller, packageRef, targetName, postQueryErr)
		return ""
	}
	postState, stillInstalled := packageStateFor(postStates, packageID)
	if stillInstalled && !postState.ExplicitInstalled {
		return "ERR_PKG_DEMOTED_TO_DEPENDENCY"
	}
	if stillInstalled && postState.ExplicitInstalled {
		log.Printf("%s: package %s remains explicitly installed in %s after uninstall", caller, packageRef, targetName)
		return "ERR_PKG_UNINSTALL_FAILED"
	}

	return ""
}

func UninstallPackage(ctx context.Context, targetName string, identifier string) string {
	req, ok := buildPackageRequest(identifier)
	if !ok {
		return "ERR_PKG_INVALID_IDENTIFIER"
	}

	targetDir, errCode := pkgResolveTargetDir(targetName)
	if typ := contentPackageType(req.packageID); errCode == "ERR_UWP_UNSUPPORTED_FEATURE" && typ != "" && typ != "mcmod" {
		targetDir, errCode = contentTargetDir(targetName)
	}
	if errCode != "" {
		return errCode
	}

	return uninstallPackageByID(ctx, "UninstallPackage", targetName, targetDir, req.packageID, req.requestRef)
}

// DeleteMod respects package ownership even when a local package is absent
// from the online catalogue and consequently appears as an ordinary mod.
func DeleteMod(ctx context.Context, targetName, folder string) string {
	targetDir, code := pkgResolveTargetDir(targetName)
	if code != "" {
		return code
	}
	states, err := queryPackageStates(ctx, targetDir)
	if err != nil {
		return pkgmgr.ErrorResult("ERR_PKG_QUERY_FAILED", err)
	}
	var owner *pkgmgr.PackageInstallState
	for _, state := range states {
		for _, f := range state.Folders {
			if strings.EqualFold(f, strings.TrimSpace(folder)) {
				if owner != nil {
					return "ERR_PKG_UNINSTALL_FAILED"
				}
				copy := state
				owner = &copy
				break
			}
		}
	}
	if owner != nil {
		return uninstallPackageByID(ctx, "DeleteMod", targetName, targetDir, owner.ID, owner.Identity)
	}
	return mods.DeleteMod(targetName, folder)
}

func GetPackageInstallStates(ctx context.Context, targetName string, identifiers []string) []types.PackageInstallStateEntry {
	requests := make([]packageInstallStateRequest, 0, len(identifiers))
	for _, identifier := range identifiers {
		requests = append(requests, buildPackageInstallStateRequest(identifier, identifier))
	}

	entries, err := queryPackageInstallStates(ctx, targetName, requests)
	if err != nil {
		log.Printf("GetPackageInstallStates: the package manager query failed in %s: %v", targetName, err)
	}
	return entries
}

func GetPackageInstallState(ctx context.Context, targetName string, identifier string) types.PackageInstallState {
	entries := GetPackageInstallStates(ctx, targetName, []string{identifier})
	if len(entries) == 0 {
		return types.PackageInstallState{
			Identifier: normalizePackageIdentifier(identifier),
			Error:      "ERR_PKG_QUERY_FAILED",
		}
	}
	return entries[0].State
}

// GetInstalledPackageStates lists every installed package of targetName, with
// the mod folders the workspace records as its files. A package manager
// failure yields no entries: callers then fall back to matching catalogue
// names, as without install records.
func GetInstalledPackageStates(ctx context.Context, targetName string) []types.PackageInstallStateEntry {
	targetDir, errCode := pkgResolveTargetDir(targetName)
	if errCode == "ERR_UWP_UNSUPPORTED_FEATURE" {
		// UWP has no mods, but its imported packs and worlds have owners.
		targetDir, errCode = contentTargetDir(targetName)
	}
	if errCode != "" {
		return []types.PackageInstallStateEntry{}
	}
	states, err := queryPackageStates(ctx, targetDir)
	if err != nil {
		log.Printf("GetInstalledPackageStates: the package manager query failed in %s: %v", targetName, err)
		return []types.PackageInstallStateEntry{}
	}
	keys := make([]string, 0, len(states))
	for key := range states {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	entries := make([]types.PackageInstallStateEntry, 0, len(keys))
	for _, key := range keys {
		state := states[key]
		if !state.Installed || strings.TrimSpace(state.ID) == "" {
			continue
		}
		entries = append(entries, types.PackageInstallStateEntry{
			IdentifierKey: state.ID,
			State: types.PackageInstallState{
				Identifier:        state.ID,
				PackageRef:        state.Identity,
				Installed:         true,
				ExplicitInstalled: state.ExplicitInstalled,
				InstalledVersion:  state.InstalledVersion,
				Folders:           append([]string(nil), state.Folders...),
				Name:              state.Name,
				Logo:              state.Logo,
				Description:       state.Description,
				Tags:              append([]string(nil), state.Tags...),
				Content:           packageContentDirs(state.Content),
			},
		})
	}
	return entries
}

// packageContentDirs converts the Bedrock content of a package.
func packageContentDirs(dirs []pkgmgr.ContentDir) []types.PackageContentDir {
	if len(dirs) == 0 {
		return nil
	}
	out := make([]types.PackageContentDir, len(dirs))
	for i, d := range dirs {
		out[i] = types.PackageContentDir{Kind: d.Kind, Path: d.Path}
	}
	return out
}
