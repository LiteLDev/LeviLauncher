package mcservice

import (
	"context"
	"log"
	"strings"

	lip "github.com/LiteLDev/lip/sdk/go"
	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/LiteLDev/lip/sdk/go/versions"
	"github.com/liteldev/LeviLauncher/internal/liphost"
	"github.com/liteldev/LeviLauncher/internal/pkgmgr"
)

// arkePackageID is Arke's package id.
const arkePackageID = "github.com/LiteLDev/Arke"

// arkePlatform is the platform Arke is installed for: the game's.
const arkePlatform = "win-x64"

// arkeGameVersion is the game version of an instance; replaced in tests.
var arkeGameVersion = func(targetName string) string { return GetVersionMeta(targetName).GameVersion }

// EnsureArke installs Arke into the instance targetName unless it is
// installed: the newest version that the game of the instance supports,
// after the LeviLamina it needs when the instance has none.
func EnsureArke(ctx context.Context, targetName string) string {
	if _, errCode := pkgResolveTargetDir(targetName); errCode != "" {
		return errCode
	}
	states := map[string]lipcatalog.InstallState{}
	for _, e := range GetPackageInstallStates(ctx, targetName, []string{arkePackageID, leviLaminaPackageID}) {
		st := lipcatalog.InstallState{
			Installed: e.State.Installed,
			Explicit:  e.State.ExplicitInstalled,
		}
		if v := strings.TrimSpace(e.State.InstalledVersion); v != "" {
			st.Version = &v
		}
		if errStr := strings.TrimSpace(e.State.Error); errStr != "" {
			st.Error = &errStr
		}
		states[pkgmgr.PackageKey(e.IdentifierKey)] = st
	}
	arke := states[pkgmgr.PackageKey(arkePackageID)]
	if arke.Error != nil && *arke.Error != "" {
		return *arke.Error
	}
	if arke.Installed {
		return ""
	}

	d, err := pkgFetchDetail(ctx, arkePackageID)
	if err != nil {
		log.Printf("EnsureArke: fetching %s failed: %v", arkePackageID, err)
		return "ERR_PKG_INDEX_UNAVAILABLE"
	}
	variants := liphost.DetailVariants(d, "client", arkePlatform)
	if len(variants) == 0 {
		return "ERR_PKG_NOT_FOUND"
	}
	variant := variants[0]
	var loaders *lipcatalog.LoaderList
	if raw, err := fetchLeviLaminaVersionDB(); err == nil {
		loaders = liphost.LoaderListFromDB(raw)
	} else {
		log.Printf("EnsureArke: fetching the LeviLamina version list failed: %v", err)
	}
	gameVersion := arkeGameVersion(targetName)
	var gamePtr *versions.GameVersion
	if gv, ok := versions.ParseGame(gameVersion); ok {
		gamePtr = &gv
	}
	loaderState := states[pkgmgr.PackageKey(leviLaminaPackageID)]
	plan := lipcatalog.Decide(lipcatalog.PlanInput{
		Variant: variant,
		Game:    gamePtr,
		Loaders: loaders,
		Loader:  loaderState,
		Package: arke,
	})
	blocker := ""
	if plan.Blocker != nil {
		blocker = *plan.Blocker
	}
	switch blocker {
	case "":
	case lip.CodeGameVersionUnsupported, lip.CodeLLNoCompatibleVersion:
		return "ERR_ARKE_GAME_UNSUPPORTED"
	default:
		return blocker
	}
	if plan.NeedsLoader {
		if loaderState.Installed {
			return "ERR_ARKE_NEEDS_LL_CHANGE"
		}
		llVer := ""
		if plan.LoaderVersion != nil {
			llVer = *plan.LoaderVersion
		}
		if r := InstallLeviLamina(ctx, gameVersion, targetName, llVer); r != "" {
			return r
		}
	}
	ver := ""
	if plan.Version != nil {
		ver = *plan.Version
	}
	return InstallPackage(ctx, targetName, variant.PackageArgument, ver)
}
