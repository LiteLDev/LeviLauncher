package mcservice

import (
	"context"
	"log"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/modindex"
)

// Shader packs written for Iris and OptiFine (CurseForge's Java Edition
// "Shaders" class) run on Bedrock with the mod Arke. They install as the
// packages curseforge.com/<project id> (InstallCurseForgeFile), which
// depend on Arke; EnsureArke installs Arke first, so that the LeviLamina it
// needs is the one of the game of the instance.

// arkePackageID is Arke's package id.
const arkePackageID = "github.com/LiteLDev/Arke"

// arkePlatform is the platform Arke is installed for: the game's.
const arkePlatform = "win-x64"

// arkeGameVersion is the game version of an instance; replaced in tests.
var arkeGameVersion = func(targetName string) string { return GetVersionMeta(targetName).GameVersion }

// EnsureArke installs Arke into the instance targetName unless it is
// installed: the newest version that the game of the instance supports,
// after the LeviLamina it needs when the instance has none. It does not
// change an installed LeviLamina (ERR_ARKE_NEEDS_LL_CHANGE): other mods may
// depend on it, so the user installs Arke from its page instead.
func EnsureArke(ctx context.Context, targetName string) string {
	if _, errCode := pkgResolveTargetDir(targetName); errCode != "" {
		return errCode
	}
	states := map[string]modindex.InstallState{}
	for _, e := range GetPackageInstallStates(ctx, targetName, []string{arkePackageID, leviLaminaPackageID}) {
		states[modindex.LookupKey(e.IdentifierKey)] = modindex.InstallState{Installed: e.State.Installed,
			Explicit: e.State.ExplicitInstalled, InstalledVersion: strings.TrimSpace(e.State.InstalledVersion),
			Error: strings.TrimSpace(e.State.Error)}
	}
	arke := states[modindex.LookupKey(arkePackageID)]
	if arke.Error != "" {
		return arke.Error
	}
	if arke.Installed {
		return ""
	}

	d, err := pkgFetchDetail(ctx, arkePackageID)
	if err != nil {
		log.Printf("EnsureArke: fetching %s failed: %v", arkePackageID, err)
		return "ERR_PKG_INDEX_UNAVAILABLE"
	}
	// The game is the Windows build on every host (macOS runs it in Wine,
	// and the package engine installs for win-x64 there), so Arke is read
	// for that platform, not the platform of the launcher.
	pkg, ok := modindex.ParsePackageFor(d, modindex.TargetSide, arkePlatform)
	if !ok {
		return "ERR_PKG_NOT_FOUND"
	}
	variant, ok := pkg.DefaultVariant()
	if !ok {
		return "ERR_PKG_NOT_FOUND"
	}
	var db modindex.LoaderDB
	if raw, err := fetchLeviLaminaVersionDB(); err == nil {
		db = modindex.NormalizeLoaderDB(raw)
	} else {
		log.Printf("EnsureArke: fetching the LeviLamina version list failed: %v", err)
	}
	gameVersion := arkeGameVersion(targetName)
	plan := modindex.Decide(modindex.PlanInput{Variant: variant, GameVersion: gameVersion, DB: db,
		Loader: states[modindex.LookupKey(leviLaminaPackageID)], Pkg: arke})
	switch plan.Blocker {
	case "":
	case modindex.BlockGameUnsupported, modindex.BlockNoCompatibleLoader:
		return "ERR_ARKE_GAME_UNSUPPORTED"
	default:
		return plan.Blocker
	}
	if plan.NeedsLoader {
		if plan.ReplacesLoader {
			return "ERR_ARKE_NEEDS_LL_CHANGE"
		}
		if r := InstallLeviLamina(ctx, gameVersion, targetName, plan.LoaderVersion); r != "" {
			return r
		}
	}
	return InstallPackage(ctx, targetName, variant.PackageIdentifier, plan.Version)
}
