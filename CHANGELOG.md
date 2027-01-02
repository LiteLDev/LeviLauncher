# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Added

- On Windows, double-clicking the title bar maximizes the launcher window, or restores it (#152)

### Fixed

- Instance backups in **Safe mode** include the game's settings (`options.txt`, the server list, the active global resource packs and their settings), and every backup of the game data includes the instance icon. Restoring to an instance of another account gives its player the settings, without the account and skin in them; an icon other than the backup's is a conflict to decide, as other files are ([#358](https://github.com/LiteLDev/LeviLauncher/issues/358))
- **All Packages** and the list of a shared modpack show the names of packages, packs and worlds with their Minecraft formatting instead of the raw `§` codes; tooltips, messages and the delete and uninstall dialogs show them without the codes, and search and sorting ignore them. White text (`§f`) is readable in the light theme ([#366](https://github.com/LiteLDev/LeviLauncher/issues/366))

## [1.2.0-beta.8] - 2026-12-31

### Added

- Added background mod updates, one-click update, and corner launcher update badge (#383)
- Supported NetherNet MOTD probing in server list [#353] (#386)
- Unifyed instance management and streamline mod and resource management [#384] (#385)

### Changed

- Migrateed internal lip implementation to github.com/LiteLDev/lip/sdk/go (#375)

### Fixed

- Fixed local content and window controls (#370)
- Stop auto-activating installed packs in existing client worlds (#382)

## [1.2.0-beta.7] - 2026-12-11

### Added

- The Marketplace's **Category** filter adds **Add-ons** (behavior or resource packs) and **Worlds**, as on levimc.org, which now lists packages that do not depend on LeviLamina: a mod is in each category its latest version installs (the catalogue's `kinds`), a modpack only in **Modpacks**. Add-ons and worlds are marked so in the list. Links take `?category=addon,world`, and `mod search --json` reports each mod's `categories`
- `.mcmodpack` is the file extension of modpacks, as in lip and LeviLauncher-Android: a ZIP archive whose `lip.toml` depends on `@modpack` and on the game. Importing, dropping or opening a `.mcmodpack` offers its new instance, `mod import` and `instance create --modpack` take it, and the installer (Windows) and the app bundle (macOS) open `.mcmodpack` files with the launcher (**Levi Modpack**). A `.mcmodpack` that is not such a modpack is refused (`ERR_NOT_A_MODPACK`); `.zip` modpacks are still imported
- The game dependency `github.com/LiteLDev/minecraft`, the client counterpart of `github.com/LiteLDev/bds`: a client entry that depends on it needs the instance's game version to satisfy its range. It names no repository and is never downloaded; installing a package whose range the instance's game misses fails and says which Minecraft it needs. A modpack with it is set up on the newest released game in its range that a LeviLamina it accepts supports, or without LeviLamina on the newest released game in its range when it does not depend on LeviLamina. Only the client entry of a package with both a server and a client entry is read
- Mods, packs, add-ons and worlds that are no LeviMC package are installed through the package manager as content packages the launcher defines itself, in the domain `levimc.internal`: a mod is `levimc.internal/mcmod/<mod name>`, a pack `levimc.internal/mcpack/<header uuid>`, an add-on `levimc.internal/mcaddon/<slug of its file name>` and a world `levimc.internal/mcworld/<slug of its level name>`, at the version its `manifest.json` gives as a.b.c (otherwise 0.0.0). Each is a `lip.toml` with one embedded asset of its type, kept in the instance at `.lip/local/<sha256>` and recorded as its source, so it never depends on the file picked and never goes to the network. Importing (the import button, drop, `import`, `mod import`, `pack import`, `world import`, `cf install`) installs them this way, so they can be exported, replaced by importing them again, and uninstalled; a `.dll` is imported as before
- Hook commands of packages are confirmed first, as in lip: the first time a package with hook commands is installed (or uninstalled), and whenever its commands change, the launcher lists them and asks whether to run them (**Run commands** / **Skip commands**); skipping installs the package without them. The confirmed commands are recorded per instance in `.lip/state.json` (`hooks_confirmed`, the SHA-256 of their JCS form, shared with lip). The setting **Run hook commands** (`run_hooks` in `config.json`, `config set run-hooks on|off`) turns them off; on the command line `--no-hooks` skips them and `--yes`, or no terminal, answers yes
- Mods, packs and worlds put into an instance by hand are adopted when the launcher first opens the instance and before every package operation: each is recorded as its content package (only the state file and `.lip/local` change; content that cannot be read is left alone)
- A name without a path prefix as a key of `deps` (`bds`, `minecraft`, `LeviLamina`) means `github.com/LiteLDev/<name>`, as on the command line
- The entry of a modpack may have any number of `mcmod` assets, each installed into `mods/<its mod name>/`

### Changed

- `github.com/LiteLDev/bds` is, like `github.com/LiteLDev/minecraft`, a virtual package that is never fetched: the game dependency of a server entry
- Instances that are not isolated, and UWP instances, install the Bedrock content of packages into the shared game data (`games/com.mojang`) instead of refusing it; a world whose name is taken is kept and reported as skipped (**World exists; skipped.**)
- An export puts mods, packs, add-ons and worlds added by hand or imported into the file as `.mcmod`, `.mcpack`, `.mcaddon` and `.mcworld` assets (never as dependencies or under `files/`); the **Mods** and **Add-ons** groups of the preview say so. The file is named `<name>-<version>.mcmodpack`, and `instance export` writes that file when `-o` is left out
- Install links are `levimc://install/<mod id>[?version=][&variant=][&side=server|client]`, the scheme lip and LeviLauncher-Android read with the same grammar; `levilauncher://` links are no longer read, and setup and the app bundle register `levimc` instead (removing the old key). A link of the server (`side=server`) is handed to lip (`lip --uri <link>`, found on `PATH` or where lip installs itself); without lip the mod's page says to install it. `LeviLauncher --uri <link>` opens a link, as lip does for links of the client; a fragment is ignored and `side` must be exactly `server` or `client`
- Exports use lip's modpack layout: mods, packs, add-ons and worlds under `content/mcmod/`, `content/mcpack/`, `content/mcaddon/` and `content/mcworld/`, and the configuration of mods under `config/mcmod/<mod>/`, placed into `mods/` and listed in `preserve` (no longer under `files/`, which keeps only the files of local packages)
- Whether a mod version runs on an instance's game follows the catalogue's `games.client` (the game versions levimc.org works out along all its dependencies) when it lists them; otherwise the version's own LeviLamina and game ranges and the LeviLamina version database decide as before, and a version that declares neither takes those of its dependencies, breadth-first up to 8 levels deep
- The mod catalogue is used for 10 minutes (was 30), then revalidated: the command line asks levimc.org with `If-None-Match`/`If-Modified-Since` and downloads only the documents that changed, and the window's requests revalidate the WebView's HTTP cache the same way; offline, the last copy is used however old
- `levimc.internal/` is never shown: content packages appear as `mcmod/<name>`, `mcpack/<uuid>` and so on
- Every export is a modpack (`@modpack`) written as `.mcmodpack`, depending on the instance's game version (1.21.130.3 is `"github.com/LiteLDev/minecraft" = "1.21.130"`) and on LeviLamina only when the instance has it; there are no content packs any more. An instance whose game version is unknown or is not of that form cannot be exported (`ERR_MODPACK_NO_GAME_VERSION`)
- A `.mcmodpack` must have the game dependency; a `.zip` modpack without it is still set up for its LeviLamina as before
- The **Marketplace** card is now the **Resource Hub** and the Marketplace page is now **LeviMC**, as in LeviLauncher-Android; its developer guide, the deep-link errors and the diagnostics check follow

### Fixed

- Mirrors are turned on automatically by the same region rule as lip and LeviLauncher-Android: a mainland-China time zone (Asia/Shanghai, Asia/Chongqing, Asia/Chungking, Asia/Harbin, Asia/Urumqi, PRC; on Windows "China Standard Time") or a locale with the region CN, or the bare language `zh`. On Windows either is enough; before, both the time zone and a Chinese (Simplified) locale were needed
- A LeviMC package (`lip.toml` at its root) shipped as `.mcmod` installs as a package instead of failing with `ERR_PKG_LOCAL_NOT_A_PACKAGE`, from the launcher and from `mod import`

## [1.2.0-beta.6] - 2026-12-08

### Added

- A **Configure** button in a mod's details edits its configuration files as lip does: the `.json` and `.toml` files below the mod's `config/` folder and its `config.json` and `config.toml`. The editor is a tree (objects, arrays, text, numbers, booleans); a JSON file may hold comments and trailing commas; saving a TOML file keeps its comments and changes only the values that changed. A JSON Schema, from `$schema` in a JSON file, a `#:schema` comment or `$schema` key in a TOML file, or `<name>.schema.json` next to the file (a file of the mod folder, or an `https://` URL kept in the cache), gives each value its title and description, marks invalid values, and rejects a change that would add an error ([#115](https://github.com/LiteLDev/LeviLauncher/issues/115))
- The CurseForge market lists Java Edition shader packs (Iris and OptiFine), which run on Bedrock with Arke, as the class **Shaders (Arke)**. A shader pack installs as the package `curseforge.com/<project id>`, extracted into `mods/arke/shaderpacks/<file name>/` and depending on Arke, so the package manager tracks, updates and uninstalls it; Arke (and the LeviLamina of the instance's game) is installed first when the instance has none, and an instance whose LeviLamina Arke cannot use asks to install Arke from its page first
- The Marketplace's filters start with **Category**: **Mods** and **Modpacks**, as on levimc.org; a mod is a modpack when its latest version is one (it depends on `@modpack`), and modpacks are marked **Modpack** in the list. Links take `?category=mod,modpack`, and `mod search` takes `--category` and reports each mod's `category` in `--json`
- **Share as modpack** on an instance's settings exports it as a modpack ZIP with `lip.toml` at its root, previewing what it shares (LiteLDev/LeviLauncher#311). Game files are never included. Packages installed from outside (LeviLamina, mods from the Marketplace or CurseForge) become exact-version dependencies; the configuration of their mods (the `.json` and `.toml` files below `config/`, and `config.json` and `config.toml`) is included and applied over theirs; worlds, packs and mods added by hand and files of local packages are put into the file. A pack with LeviLamina is a modpack (`@modpack`); one without works on any game version its content does
- Importing a modpack offers a new instance with the game and LeviLamina it was made for, reusing a downloaded installer or downloading it first, then installs the modpack there; it can also go into the current instance
- `instance export` writes an instance as a modpack (`--dry-run` lists what it shares, `--exclude` leaves items out), and `instance create --modpack <file>` sets up a new instance for a modpack and installs it
- Assets of the types `mcmod`, `mcpack`, `mcaddon` and `mcworld` can name a file of the package itself (`src`) instead of `urls`

### Changed

- The LeviMC Mods page and the **Resource Market** card are now the **Marketplace** (资源市场 / 資源市場), as on levimc.org, in lip and in LeviLauncher-Android; its developer guide, the deep-link errors and the breadcrumbs of its detail pages (**Resource details**) follow, and what it lists are resources (**Search resources…**, **Resource ID**, **No resources match.**)
- Marketplace rows (LeviMC, CurseForge and the managed resources the catalogue describes) show downloads · heat · how long ago it was updated ("3 days ago", the date as a tooltip), and detail pages the full download count and "Updated <date>"; stars are no longer shown. Counts are compact in the UI language (55.9K, 5.6万, 5.6萬), and Traditional Chinese formats numbers and dates in Taiwan usage
- Popularity ranks a mod by the larger of how many mods have more stars and how many have more downloads, over the whole catalogue, as every client of the catalogue does; heat is the value shown for that rank. **Popularity** sorts by it then by update, **Updated** and **Newest** fall back to it, and `mod search` shows DOWNLOADS and HEAT (`--sort stars` sorts by popularity)
- A version is a pre-release when it has a `-`, whatever the catalogue's flag says, for the default version, updates and deep links
- The CurseForge sort options are translated
- Traditional Chinese uses 解除安裝, 發布, 預發行, 相依 and 套件 throughout

### Fixed

- The **Mods** card on the home page names a mod and shows its logo as the Mods page does: as the Marketplace describes the package that installed it, else as its manifest
- A resource in a management list (mods, packs, worlds, packages) shows one name; its own name, when the Marketplace's differs, is on its details page
- Versions are shown as they are (`1.1.6`), without a `v` before them, on the home page, the packs pages, resource details and LeviWineBridge
- On the Mods page, a mod's version is a chip aligned with its name, as on the Packages page

## [1.2.0-beta.5] - 2026-12-05

### Added

- One **Import** button on the Content and Mods pages, dropping files on either page, and opening files with the launcher all take any resource: `.mcworld`, `.mcpack`, `.mcaddon`, `.mcmod`, `.zip`, `.toml`, `.dll` or a folder (from the button's **Choose folders…**). A `.zip` or folder is read as, in this order, a LeviMC package (`lip.toml` at its root), a mod (a mod `manifest.json`), a world (`level.dat`), or packs
- Importing a `.dll` asks for its mod manifest in a form (name, version, type, author) with a live preview of the `manifest.json` it writes
- The `import` command imports any of these into an instance, choosing what each file or folder is the same way
- A **Packages** page, first under **Resource Management**, lists the packages installed in an instance (LeviMC mods and CurseForge add-ons, packs and worlds) with the mods, packs and worlds each installed, and uninstalls them

### Changed

- Menus and selects open on the side of their button with room for them (below, above, right or left, measured each time they open) and never cover the title bar; tab bars keep each label on one line and, when the tabs do not fit, lay them out on several rows in aligned columns; scroll bars are hidden everywhere while scrolling still works
- The launcher window can be as small as 600x400, so it fits as a window on a 640x480 screen; a saved or default size larger than the screen is shrunk to fit it. On short windows the sidebar tightens, and pages whose list scrolls under a fixed header (the mod catalogue, CurseForge, downloads, instances and content lists) scroll as a whole
- The home page's **Content Management** card is now **Resource Management** and **Content Download** is now **Resource Market**; the mod, resource management and resource market cards sit side by side and fill the page below the launch card without the page scrolling, or, on windows narrower than 768px or not taller than 560px, stack with three rows each while the page scrolls; they line up with the launch card, and the mod card shows each mod's logo (from the mod catalogue), version and author, with **Manage mods** in its title bar. The entries of **Resource Management** (worlds, behavior packs, resource packs, skin packs, all packages, servers and screenshots by default) and of **Resource Market** (LeviMC before CurseForge) can be dragged into another order (or moved with Alt and the arrow keys), which the content page and the home page share
- Installing a file from a CurseForge page or with `curseforge install` installs it as the package `curseforge.com/<project id>` on isolated GDK instances, with the files it requires, so the package manager tracks it and can update or uninstall it; installing another file of the project replaces it. UWP and non-isolated instances, skin packs for games up to 1.26.0, worlds when no player profile can be chosen automatically, and worlds for a player named with `-p` are still downloaded and imported
- A behavior pack and a resource pack that a CurseForge project releases together as two files install together as one package, whichever of the two is chosen
- The package state records the worlds a package's `.mcworld` files went to (kept when the package is uninstalled)

### Removed

- A `tooth.json`, or a `.zip` or folder with only a `tooth.json`, is no longer imported as a LeviMC package; packages with `lip.toml` are

## [1.2.0-beta.4] - 2026-12-04

### Changed

- Allowed trial keys [#332] [#333]

## [1.2.0-beta.3] - 2026-12-04

### Added

- Added **Change version** under **Instance Settings → Manage** for UWP instances: an instance can be upgraded or downgraded in place to another build of its channel, keeping its worlds, packs, mods and settings instead of setting up a new instance; the whole instance can be backed up first, and a failed upgrade restores the previous build. GDK instances do not offer it, since their builds are always downloaded whole and a new instance can import the old one's data
- A UWP upgrade can download only what changed: the new build is assembled from the instance's unchanged files plus the changed 64 KiB blocks fetched from Windows Update, verified against Microsoft's package signature and block map (for example 57 MB instead of 930 MB from 1.21.113.1 to 1.21.114.1)
- Downloads run in a queue of at most two at a time, can be paused and resumed from the task center, and show their progress from any page in the title bar
- LeviMC packages can be installed from a local `.zip` with `lip.toml` at its root or from a `.toml` package file on the Mods page (import or drop), and from a folder too with `mod import`; they are installed with what they need. A `.toml` file alone installs a package whose files are all downloaded
- `curseforge.com/<project id>` names a Bedrock add-on, pack or world of CurseForge as a package: it can be a dependency of a mod and installed by id, choosing the newest file made for the instance's game, with the files it requires; a `levilauncher://install/curseforge.com/<id>` link opens its CurseForge page
- A package can override files of the packages it depends on: the overridden files are kept under `.lip/overrides` and restored when the overriding package is uninstalled
- The mod catalogue can be sorted by popularity, as levimc.org/mods does (`mod search --sort popularity`)

### Changed

- Resolving mods sends fewer requests and runs them side by side: git commands go straight to the server, git objects read once are kept while the launcher runs, an uninstall reads only version tags, and the next candidates are read ahead
- The GitHub proxy takes the whole GitHub URL (`<proxy>/https://github.com/...`) for every GitHub download, as levimc.org documents; package downloads are cached in the launcher's own cache folder (`Cache/Packages`), and the launcher no longer reads another tool's `config.toml`
- Package error codes are named `ERR_PKG_*` (`ERR_LEVILAMINA_INSTALL_FAILED` for LeviLamina); `config.json` stores `github_proxy` and backups store `packages`, while the earlier keys are still read

### Fixed

- The Mods page's guide to publishing a mod opens LeviMC's tutorial (`levimc.org/tutorials/develop/publish-a-package/`) directly; the lip page it pointed to only redirects there
- Mods installed as LeviMC packages are linked to their package by the mod folders the package manager records, so a package whose catalogue name differs from its mods' manifest names (for example TACZ Bedrock, which installs the `tacz` folder) is no longer shown as a normal mod, and its update and uninstall actions work
- Mods can be installed into an instance at the root of a drive
- UWP packages are now installed with their real file names: percent-encoded part names such as `accessibility%400.5x.icon-….png` or `reducer_wood_block_and%20stripped_all.json` are written as `accessibility@0.5x.icon-….png` and `reducer_wood_block_and stripped_all.json`, the names the game opens; instances installed before keep the old names until they are upgraded or reinstalled
- On macOS, the Wine shim dispatches internal Xbox SDK HTTP callbacks so the in-game social views can load. A compatible LeviWineBridge updates the online presence payload and its signature together.
- On macOS, the profile overview now loads instead of spinning. Achievement queries are title-scoped by the account's token, so the game's Windows title ID returns nothing for an Android-title token; the shim publishes the token's title and LeviWineBridge retargets those queries, which also restores the achievements list and gamerscore

## [1.2.0-beta.2] - 2026-11-27

### Added

- On macOS, Wine settings can limit the frame rate, force VSync on or off, upscale with MetalFX from 1.33× to 4×, render at Retina resolution, show the Metal performance HUD, and choose the graphics backend (D3DMetal, Mullion or VKD3D-Proton) and the D3DMetal version (#302)

### Changed

- On macOS, the launcher installs MetalSharp Wine instead of Sikarugir, and needs macOS 15 or later. An existing Sikarugir setup keeps working: "Upgrade to MetalSharp Wine" creates a separate Wine prefix, and the old runtime can be removed afterwards to free space without affecting worlds or mods (#302)
- On macOS, the Wine installation can run in the background, and the game shows its own name in the menu bar (#302)

### Fixed

- On macOS, content folders are no longer created with a backslash in their name, such as `Instances\<name>` (#301)
- On macOS, a package install script that exits successfully no longer fails with `WaitDelay expired before I/O complete` (#300)

## [1.2.0-beta.1] - 2026-11-26

### Added

- macOS support (Apple silicon), released as `LeviLauncher-macos-arm64-installer.dmg`: the launcher window, Microsoft sign-in, Store licenses, GDK unpacking and the package manager run natively, while the Windows GDK game, its mods and package install scripts run through Wine. Wine is set up on the first install or in Settings, the GDK compatibility components are deployed on the first launch, and Xbox sign-in goes through the web page (#280)
- On macOS, LeviWineBridge is offered together with LeviLamina on the install page, and Instance Settings → Loader has a row under LeviLamina to install, enable or update it (#295)
- On macOS, the command-line mode works, the launcher updates itself from the release DMG, the top bar leaves room for the window buttons, and UWP download options are hidden (#296)
- Error dialogs, the package task console and the download manager explain the likely causes of a failure and the steps to fix it, with a link to the matching question of the LeviMC FAQ. A "Run diagnostics" button checks the runtimes, Windows settings, disk, account and network, and lists the problems found with buttons to fix them (#281)
- `levilauncher://install/<mod id>[?version=<version>][&variant=<variant>]` links, such as `levilauncher://install/github.com/LiteLDev/Arke?version=0.1.6`, open the mod on the LeviMC Mods page with that version and variant ready to install, in the running launcher or a new one. Nothing is installed until you pick the instance, from those whose game version the mod supports, and confirm; a link to a mod that is not in the catalogue, a version that is not a SemVer version (no branches, tags, URLs or paths) or any other action is refused. Setup and the MSIX package register the scheme on Windows, and the app bundle on macOS (#289)

### Changed

- A GDK install that fails while unpacking shows the underlying cause after the reason

### Fixed

- When Xbox Live cannot be reached, the download page, the account menu and diagnostics say so instead of asking a signed-in user to sign in again; the avatar shows a warning with "Run diagnostics", "Retry" and "Sign in" (#282)
- The download page shows a failure with a hint, instead of an empty list, when no source of the version list can be reached (#282)
- A proxy set with `HTTP_PROXY` or `HTTPS_PROXY` is no longer described as the Windows proxy, and the failures an unreachable proxy causes are listed under it instead of as separate problems (#282)
- A running game is recognised when its folder path has 8.3 short names (such as `C:\Users\JOHNSM~1`), so the launcher no longer starts a second copy or misses the game's window (#294)

## [1.1.0] - 2026-11-12

### Added

- Added a command-line mode: `LeviLauncher.exe` with a `<noun> <verb>` command (for example `play`, `install`, `instance list`, `mod install`, `mod search`, `curseforge search`) runs in the terminal and exits; without arguments the launcher window opens as before
- The LeviMC Mods page can filter by tags, license, dependencies and author, shows how many mods each choice leaves, and lists active filters as removable chips; mod pages show the author's GitHub profile, the license, the featured tags, pre-release versions and each version's dependencies. `mod search` takes the same filters with `--tag`, `--license`, `--dep` and `--author`
- Added a preset picker next to the package manager's GitHub proxy field in Settings; a custom proxy URL can still be typed in
- Launch, register, mod install/uninstall and cache-clean error dialogs show the likeliest causes in plain words, the technical detail, a copy button and a button to open the launcher logs folder

### Changed

- Replaced the external lip with a built-in lip-compatible package manager, so lip and the .NET runtime no longer need to be installed. It follows lip v0.40: packages are read from `lip.toml` and recorded in `.lip/state.json` with `side` and `platform`. Existing `tooth_lock.json` installs and older `state.json` files are migrated automatically, and packages with only a `tooth.json` keep working, including their `X#client` dependencies on packages now released with `lip.toml` (#270)
- Packages, LeviLamina included, are installed from the variant their release provides for this platform (`client`, else the default variant), and are updated and uninstalled in place; an instance never ends up with both the old `X#client` and the new `X` of the same package (#270)
- Renamed the `Third-party Components` settings tab to `Package Management`, with cache cleanup as its own item (#269)
- The LeviMC Mods page reads the new levimc.org/mods catalogue: it lists mods with a client build for this platform, searches like the site, and sorts by Relevance, Stars, Updated or Newest
- Unified the storage layout: settings live in `%APPDATA%\LeviLauncher`, while logs, accounts, instances, backups and cache live in `%LOCALAPPDATA%\LeviLauncher`; existing data is migrated once at startup without deleting anything
- The launcher updates itself from the `LeviLauncher.zip` asset of the GitHub release; with the mirror source on, it tries gh-proxy.org mirrors first and falls back to GitHub
- Nothing is fetched from jsDelivr any more, and the default GitHub proxy is now `https://gh-proxy.org/https://github.com`
- The automatic theme works out sunrise and sunset on the device instead of looking up the location by IP, and the default package icon and the RhyMC logo are bundled with the launcher
- On the install page the "Install LeviLamina" switch starts on, the default instance name is "My <version> Instance", and the installing card goes straight to the progress details
- Search, sort and filter bars of list pages and the headers of scrolling dialogs stay in place while only the list scrolls
- Renamed the close-to-tray setting to "Hide to tray on close"; closing the window while an install or update is running hides the launcher to the tray instead of quitting

### Fixed

- In GDK versions started by the launcher, in-game buttons that open a file dialog (choosing a skin, importing a world, exporting a structure) work again instead of freezing the game or doing nothing
- Installing a GDK version no longer fails over and over with `ERR_NATIVE_MSIXVC: missing device STS`; when the device token still cannot be obtained, the error is `ERR_AUTH_DEVICE_TOKEN` with the step that failed, and GDK install errors in the GUI and CLI include the reason after the code
- The package page no longer crashes with `RangeError: Invalid language tag` for languages such as `zh_CN`, and numbers, dates and times follow the launcher's UI language (#268)
- The gh-proxy.org and ghproxy.vip GitHub proxy presets no longer fail with 404, and a proxy saved in the old form is completed automatically
- Removed duplicate busy indicators and empty progress tracks, aligned simultaneous lip task progress bars, and fixed CurseForge download progress mixing in other downloads and the launcher update bar animating after the download finished
- Package and CurseForge detail pages no longer scroll when their content is short, Gaming Services is no longer checked when only UWP instances are used, and the saved window size is no longer overwritten with a minimized or maximized size
- Brought the built-in lip in line with lip's package-engine fixes for quoted script paths, preserved files, dependency versions, the `mods` folder and local paths with special characters

## [1.1.0-beta.7] - 2026-11-12

### Added

- Packages released with `tooth.json` keep working once the packages they depend on are released with `lip.toml`: on a client instance, a `tooth.json` dependency such as `LeviLamina#client` or `LegacyScriptEngine#client_lua` is looked up as `LeviLamina` or `LegacyScriptEngine#lua` when the release found is a `lip.toml` one, which no longer has `client` variants (#270). Dependencies written in a `lip.toml` are never changed: a `lip.toml` package that needs the client build of a package still released with `tooth.json` must name `X#client` itself

### Changed

- An instance never ends up with both the old `tooth.json` client build (`X#client`) and the new `lip.toml` package (`X`) of the same package: installing or updating to a `lip.toml` release replaces `X#client` in place, and moving back to a `tooth.json` release replaces `X` with `X#client` (#270)
- Installing or updating LeviLamina and catalogue mods picks `X#client` or `X` from the release being installed, and the LeviLamina version that matches the game is only moved when the move is to its `lip.toml` release (#270)
- When the catalogue cannot be reached, a mod is installed as `X` instead of `X#client` only when its release has no `client` variant, no longer after any download error (#270)

## [1.1.0-beta.6] - 2026-11-10

### Changed

- Renamed settings tab `Third-party Components` to `Package Management`, drop 'lip' wording, make cache cleanup its own item (#269)

### Fixed

- Pass BCP 47 locale tags to Intl formatting (#268)
  i18next stores languages as app codes like zh_CN, which Intl rejects with
  RangeError: Invalid language tag, crashing the LIP page. Add toIntlLocale /
  getIntlLocale and use them for every toLocale* call so numbers, dates and
  times also follow the launcher's UI language instead of the OS locale.

## [1.1.0-beta.5] - 2026-11-10

### Fixed

- Upgrading to the built-in lip that follows lip v0.40 no longer makes package operations fail with `ERR_LIP_INSTALL_FAILED` because the instance's `.lip/state.json` was written with the old keys: before the first package operation on an instance (install, update, uninstall, listing or a backup), the launcher converts `platform` to `side` and `runtime` to `platform`, in the state file and in the package files it records. Only the keys are renamed, the file is replaced atomically, and the conversion is skipped when lip could not read the result

## [1.1.0-beta.4] - 2026-11-10

### Added

- The LeviMC Mods page can filter by tags (the featured tags such as Library / API or Economy first, each with its icon; a tag can also be excluded), license (Permissive, Weak copyleft, Copyleft, Other or No license, or an exact license), dependencies and author, shows how many mods each choice leaves, and lists active filters as removable chips; a mod's page has a "More by <author>" link
- Mod pages show the author as a link to their GitHub profile, the license with its family, and the featured tags with their icons before the other tags; versions list pre-releases as such and name their dependencies
- `mod search` in the command line takes `--tag`, `--license`, `--dep` and `--author`, and its JSON output includes each mod's owner, license, license family, dependencies and game versions

### Changed

- The built-in package manager follows lip v0.40: an entry of `lip.toml` and `.lip/state.json` says where it runs with `side` (`server` or `client`) and `platform` (a runtime identifier such as `win-x64`), formerly `platform` and `runtime`. A state file with the old keys is refused with a message saying to rename them
- The LeviMC Mods page reads the new levimc.org/mods catalogue, from its JSON at `levimc.org/api/v4/mods/` (`levimc.org/mods/*.json` keeps the old JSON for earlier versions): it lists the mods with a client build for this computer's platform, searches like the site (every word must match, best matches first, in English or Chinese tag names too) and sorts by Relevance, Stars, Updated or Newest; the Name sort, the order switch and "Hotness" are gone. The game version filter uses the game versions the catalogue lists, so it works without the LeviLamina version list
- Installing a mod without choosing a variant installs its "client" variant, else its default variant, else the first other variant with a client build for this platform, as the catalogue says; an installed mod is still updated in place whatever its variant
- The developer guide on the LeviMC Mods page explains `side` and `platform` in `lip.toml` and links to lip's guide to creating packages
- `mod search --sort` takes `relevance` (the default), `stars`, `updated` or `newest`; `--sort name` and `--reverse` are gone, and `--game` matches the catalogue's game versions. The command line caches the catalogue in `lip-catalog.v4.json`
- The launcher updates itself from the `LeviLauncher.zip` asset of the GitHub release instead of the GoProxy module mirrors; with the mirror source on, it tries gh-proxy.org mirrors first and falls back to GitHub
- The default GitHub proxy of the package manager and `config` is now `https://gh-proxy.org/https://github.com` (formerly `https://github.bibk.top`), and `gh.bibk.top` is added to the presets
- The GDK version list, the LeviLamina version list and mod READMEs are no longer fetched from jsDelivr: they come from GitHub, through gh-proxy.org or gh.bibk.top first only when the mirror source is on

### Fixed

- The gh-proxy.org and ghproxy.vip presets of the package manager's GitHub proxy no longer fail with 404: they now end in `/https://github.com` (for example `https://gh-proxy.org/https://github.com`), and a proxy saved in the old form is completed automatically. `v4.gh-proxy.org` is added to the presets

## [1.1.0-beta.3] - 2026-11-09

### Changed

- The "Install LeviLamina" switch on the install page now starts on; it only takes effect when the version supports LeviLamina
- The default instance name is now "My <version> Instance", translated into the UI language
- The installing card no longer repeats the page title and a generic hint, and starts directly with the version, target and progress details

### Fixed

- In GDK versions started by the launcher, in-game buttons that open a file dialog (choosing a skin, importing a world, exporting a structure) open the dialog again instead of freezing the game or doing nothing

## [1.1.0-beta.2] - 2026-11-09

### Added

- Added a preset picker next to the LIP GitHub proxy field in Settings; a custom proxy URL can still be typed in
- Launch, register, mod install/uninstall and cache-clean error dialogs now show the likeliest causes in plain words, the technical detail of the failure, a copy button and a button to open the launcher logs folder; mod action toasts include the first cause

### Changed

- Kept the search, sort and filter bars of the resource pack, behavior pack, world, skin pack, server, screenshot and download task pages in place while only the list scrolls; scrolling dialogs (update changelog, process management, mirror selection, lip task console) likewise keep their headers and toolbars fixed
- Renamed the close-to-tray setting to "Hide to tray on close" and clarified that the minimize button still minimizes to the taskbar
- Closing the window from the taskbar or with Alt+F4 while an install or update is running now hides the launcher to the tray instead of quitting
- The automatic theme now works out sunrise and sunset on the device from the system time zone, instead of looking up the location by IP through `ip-api.com` and `sunrise-sunset.org`
- The default package icon and the RhyMC logo on the About page are bundled with the launcher instead of being loaded from GitHub and rhymc.com

### Fixed

- Removed duplicate busy indicators where a progress bar is already shown (launch dialog, lip cache cleaning, LeviLamina and lip package install dialogs, install page), and showed an indeterminate bar instead of an empty track or nothing before the first progress update
- Aligned simultaneously shown lip task progress bars and their percentages, and gave the install page's extraction bar the same style as the LeviLamina bar that follows it
- CurseForge downloads no longer show progress from other downloads running at the same time, or an invalid value when the file size is unknown
- The launcher update's download bar no longer starts animating again after the download has finished
- Detail pages for lip packages and CurseForge mods no longer scroll when their content is short
- Gaming Services is no longer checked at startup when only UWP instances are used
- The saved window size is no longer overwritten with a minimized or maximized size on close
- Installing a GDK version no longer fails over and over with `ERR_NATIVE_MSIXVC: missing device STS` when Microsoft stops accepting the launcher's registered device: the launcher registers a new device once and retries, keeping the old credential as `device.dpapi.rejected` in the accounts folder
- When Microsoft still does not issue the device token, the install error is now `ERR_AUTH_DEVICE_TOKEN` and shows which step failed with its HTTP status and fault codes, or that login.live.com could not be reached or was answered by something else (such as a proxy), instead of suggesting a damaged download
- GDK install errors in the GUI and CLI now include the failure reason after the error code
- Brought the built-in lip in line with lip's latest package-engine fixes: package scripts are passed to `cmd.exe` as written, so quoted paths work; whether a preserved file is kept, and what uninstalling removes, is decided after the package's scripts run; installed dependencies keep their versions when they still fit; updating without arguments handles sources that now give another package; the `mods` folder is only created when an operation changes files; and local paths with `%`, `#` or non-ASCII characters are recorded correctly

## [1.1.0-beta.1] - 2026-11-08

### Added

- Added a command-line mode: `LeviLauncher.exe` with a `<noun> <verb>` command (for example `play`, `install`, `instance list`, `mod install`, `curseforge search`) runs in the terminal and exits; without arguments the launcher window opens as before

### Changed

- Unified the launcher's storage layout and naming: settings live in `%APPDATA%\LeviLauncher`, while logs, accounts, instances, backups and cache live in `%LOCALAPPDATA%\LeviLauncher`; existing data is migrated once at startup without deleting anything, and the launcher keeps using the old layout until the next start if an instance is in use or a custom data folder is offline
- Replaced the external lip package manager with a built-in lip-compatible package manager, so lip and the .NET runtime no longer need to be installed or updated from Settings; existing `tooth_lock.json` installs keep working
- Aligned the built-in lip with the files of lip's format 4: packages are recorded in `.lip/state.json` and read from `lip.toml` (packages with only a `tooth.json` still work), existing `tooth_lock.json` installs are migrated automatically on the first package operation, and the GitHub proxy is read from lip's `config.toml` (a `liprc.json` is converted)
- Packages, LeviLamina included, are installed from their `client` variant, or from their default variant when they have none; installed packages are updated and uninstalled in place

## [1.0.7] - 2026-11-04

### Added

- Added mirror source switch in settings

### Changed

- Switched npm mirror to taobao mirror

## [1.0.6] - 2026-11-02

### Changed

- Switched the LeviMC Mods package index from `lipr.levimc.org/levilauncher.json` to `levimc.org/mods/index.json` and per-mod `levimc.org/mods/<tooth>/index.json`

### Fixed

- Fixed installed LeviLamina and lip packages showing as not installed with lip v0.35.0 and later
- Fixed the LeviLamina install state waiting for the LeviMC Mods index to load
- Fixed the GDK version list failing to load without a proxy by adding more catalog mirrors and recognizing the `zh_CN` UI language

## [1.0.5] - 2026-10-28

### Added

- Added GitHub proxy on settings page

### Changed

- Removed lipConfigGoModuleProxy because it has been removed from lip v0.35.0
- Bumped wails3 to v3.0.0

### Fixed

- Made `isChinaUser()` more reliable

## [1.0.4] - 2026-10-27

### Changed

- Brought the user docs in every language in line with the app: GDK / UWP support (UWP instance isolation from 1.19.70.2 on x64), the app's own labels for pages and settings tabs, lowercase lip as the package installer, the Visual C++ runtime requirement, and page titles matching the sidebar; added the UWP, WebView2 Fixed Version Runtime, wallpaper material and startup-crash sections to all translations.
- Renamed the Bedrinth mod catalog to LeviMC Mods (Chinese: LeviMC 模组 / LeviMC 模組) in every language, matching LeviMC Mods (levimc.org/mods/); its search box now reads "Search mods…".
- Switched lip npm package from @futrime/lip to @levimc/lip

### Removed

- Removed the unused client for the retired `api.bedrinth.com` service; the mod catalog already loads from `lipr.levimc.org`.

## [1.0.3] - 2026-09-22

### Added

- Added Polish localization ([#131](https://github.com/LiteLDev/LeviLauncher/issues/131)).
- Added an administrator indicator in the launcher interface and window title, with an explanation of administrator-mode sign-in behavior.

### Changed

- Bumped version to `1.0.3`.
- Ignored the Visual Studio `.vs` workspace folder.

### Fixed

- Fixed Microsoft/Xbox sign-in when running as administrator by opening the window-scoped Windows authentication prompt directly, while retaining the account picker for normal launches.
- Retried sign-in with an explicit authentication prompt when Windows requires user interaction without displaying the sign-in dialog, and improved sign-in error reporting.
- Restored the launcher logo on the startup loading and failure screens ([#133](https://github.com/LiteLDev/LeviLauncher/issues/133)).

## [1.0.2] - 2026-09-16

### Added

- Added discovery of the latest GDK Release and Preview versions directly from Xbox services when signed in, making new versions available before the historical catalog is updated.

### Changed

- Kept newly discovered GDK versions available across refreshes and launcher restarts until they are included in the historical catalog.
- Saved completed Xbox authentication key checks per UWP instance to avoid rescanning the game executable on subsequent launches.
- Lightened dialog backdrops in the light theme to keep translucent dialogs from appearing overly gray.
- Bumped version to `1.0.2`.

### Fixed

- Fixed Xbox sign-in in older UWP versions by updating outdated authentication keys during installation and before launching existing instances.
- Preserved game executables that already contain the current authentication key, including versions that contain both the old and new keys.
- Fixed unresponsive player selection and overwrite confirmation dialogs during content imports, and prevented repeated file drops from interrupting an active import.
- Made dialog borders, inset panel borders, and icon backgrounds follow the configured material opacity when a wallpaper is active.
- Fixed self-updates exiting prematurely during administrator elevation or the post-update restart by waiting for the previous launcher instance to close, and reporting a startup error if the wait times out.

## [1.0.1] - 2026-09-14

### Changed

- Bumped version to `1.0.1`.

### Fixed

- Omitted package signatures when extracting UWP installations so they can be registered as development packages.

## [1.0.0] - 2026-09-13

### Added

- Added UWP support for Minecraft Bedrock Edition.
- Added Microsoft account sign-in, showing your Xbox profile and your Release and Preview entitlements, and used for version downloads.
- Added configurable launcher behavior on game launch and exit, together with a system tray icon.
- Added interface material personalization, with presets, opacity, blur, wallpaper overlay, and readability protection saved separately for the light and dark themes.
- Added search in Settings.
- Added an installation prompt when an installer download finishes.
- Added support for a custom WebView2 Fixed Version Runtime through `--webview2-runtime-dir` or a `webview2.json` file next to the launcher executable ([#118](https://github.com/LiteLDev/LeviLauncher/issues/118)).
- Added recognition of version folders backed by junctions or symbolic links ([#127](https://github.com/LiteLDev/LeviLauncher/issues/127)).
- Documented the UWP requirements, the custom WebView2 Fixed Version Runtime, and the interface material settings in English and Simplified Chinese.

### Changed

- Game versions now load mods through the game's import table.
- Refreshed the launcher interface, including navigation, package pages, and dialogs.
- Renamed the LIP content surface to Bedrinth.
- Rewrote user-facing copy in plain language and completed all eleven languages.
- Sped up launcher startup and content management.
- Bundled the required Windows runtime components with the installer.
- Licensed the project under GPL-3.0-only.
- Enforced backend tests, frontend bundle limits, and accessibility checks in the build workflow.
- Bumped version to `1.0.0`.

### Removed

- Removed the RenderDragon shader settings.
- Removed the Ctrl+R resource reload instance setting.

### Fixed

- An invalid or duplicated mod manifest can no longer overwrite an existing mod during archive import ([#114](https://github.com/LiteLDev/LeviLauncher/issues/114)).
- Generated GDK manifests now declare the runtime packages the game needs ([#121](https://github.com/LiteLDev/LeviLauncher/issues/121)).
- The update badge now opens the latest compatible LeviLamina version ([#123](https://github.com/LiteLDev/LeviLauncher/issues/123)).
- Starting a second copy now brings the running launcher to the front instead of an unrelated window with the same title.
- The launcher icon now appears on the window and in the tray.
- Downloads no longer end up in an inconsistent state.
- Settings that fail to save now report the failure instead of showing the new value.
- The world `level.dat` editor now warns before discarding unsaved edits.
- Content pages now keep selections within their own category, and a failed load stays visible instead of showing an empty list.

## [0.3.13] - 2026-06-26

### Changed

- Bumped version to `0.3.13`.

### Fixed

- Fixed a crash on Minecraft Bedrock `1.26.31` by updating the bundled `vcruntime140_1.dll`.
- Fixed Windows build workflow configuration.

## [0.3.12] - 2026-06-06

### Added

- Added a debug mode startup path for collecting richer launcher diagnostics.
- Added a WebView2 runtime startup check before the launcher UI initializes.
- Added editing support for normal mod metadata on the Mods page.

### Changed

- Updated Japanese localization coverage.

### Fixed

- Handled Visual C++ runtime startup installation failures more reliably.
- Localized startup failure diagnostics shown before the launcher UI appears.
- Allowed closing toast notifications from the launcher UI.

## [0.3.11] - 2026-05-04

### Added

- Added startup diagnostics that write `%APPDATA%\levilauncher.exe\logs\startup.log` and surface the log path when the launcher fails before the UI appears.
- Documented startup crash recovery steps and startup log reporting in the troubleshooting guides and bug report template.

### Changed

- Started WebView2 with safer software-rendered GPU settings to reduce startup crashes on affected Windows GPU and driver combinations.
- Bumped version to `0.3.11`.

### Fixed

- Normalized detected locale aliases, including script and region variants, before selecting launcher translations.
- Corrected English download page typos in version search and version totals.

## [0.3.10] - 2026-04-07

### Added

- Added German, Spanish, French, Italian, Korean, and Portuguese locale support across the launcher.(AI)
- Expanded the documentation site with German, Spanish, French, Japanese, and Korean translations.

### Changed

- Optimized the lip download experience for users in China and streamlined related launcher settings and workflows.
- Refined the update modal changelog layout for better readability.
- Cleaned up locale keys and refreshed the repository sync scripts.
- Clarified the Lanzou password in quick start guides.
- Bumped version to `0.3.10`.
- Bumped frontend dependency `picomatch` to `4.0.4`.

### Fixed

- Prevented invalid dropped file paths from breaking frontend file handling.
- Improved Visual C++ runtime detection stability.
- Shortened lip install timeouts to reduce stalled installation flows.
- Surfaced lip cache clean results directly in Settings.
- Removed the forced GDK `1.26.0.0` registration override to avoid incorrect registrations.
- Enforced exact LeviLamina-to-game-version mapping during install and backup compatibility checks.
- Waited for the frontend dev server before launching the desktop app in local development tasks.
- Restored monospace font fallbacks to avoid incorrect font rendering in the frontend.
- Fixed broken links in the Russian documentation.

## [0.3.8] - 2026-03-18

### Added

- Added an experimental instance backup and restore workflow in instance settings, including backup scope selection and restore conflict handling.
- Expanded the documentation site with Russian and Traditional Chinese (Hong Kong) translations and updated the multilingual docs configuration.

### Changed

- Streamlined the launcher startup flow and kept startup prompts aligned with onboarding progress.
- Gated instance backup behind an explicit experimental feature toggle in Settings.
- Optimized the frontend startup bundle, introduced desktop-safe runtime shims, and unified typography across the app.
- Refined lip package, instance state, and modal handling across the launcher UI.

### Fixed

- Prevented the Mods page from being blocked while lip status is still loading, with a safer local-only fallback when lip data is unavailable.
- Prevented launcher startup from stalling when system proxy discovery fails offline.
- Refreshed the user session during launcher startup.
- Added desktop runtime fallback assets to improve packaged frontend startup resilience.
- Guarded Wails resize flag initialization and avoided nested buttons in instance cards.
- Hardened modal behavior for critical flows and hid modal close buttons by default.

## [0.3.7] - 2026-03-11

### Added

- Added LeviLamina version selection, update, and uninstall confirmation flows.
- Added privacy settings with a Microsoft Clarity consent flow.
- Added screenshot preview with in-app navigation.
- Added more launcher tips.

### Changed

- Revamped lip-aware mod and package workflows, including instance package management and version registration.
- Improved launcher-side lip package management and version registration.
- Embedded `lipd` to support local daemon-based lip operations.
- Reorganized instance-related pages and routes.

### Fixed

- Reported early startup failures before the game window appears.
- Allowed downloading other installers while one installer task is active.
- Preserved drag-restore behavior while suppressing resize cursors.
- Hardened update and launch safety, and stabilized the update and settings experience.

## [0.3.6] - 2026-02-25

### Fixed

- Disabled launcher zoom gestures on touch devices to prevent accidental UI scaling.

## [0.3.5] - 2026-02-25

### Added

- Added cross-version transfer APIs for packs and worlds in the backend.
- Added resource/world transfer flows for isolated instances.
- Added LeviLamina detection and registered-state synchronization.

### Changed

- Revamped the LIP package index and details page.
- Polished primary accents and custom theme color preview.
- Centralized table header styles in the frontend.
- Tweaked compiler flags to reduce antivirus false positives.
- Removed dead code.
- Bumped version to `0.3.5`.

### Fixed

- Prevented launch when cancel is clicked in the force-start dialog.
- Enforced minimum window size after restore and synchronized the maximize icon state.
- Kept background image size stable when toggling blur.
- Resolved desktop path from `User Shell Folders` for shortcut handling.
- Showed unregister progress modal on the home page.
- Removed hover haze on option rows.
- Unified content management page control styles.

[#332]: https://github.com/LiteLDev/LeviLauncher/issues/332
[#333]: https://github.com/LiteLDev/LeviLauncher/issues/333
[#353]: https://github.com/LiteLDev/LeviLauncher/issues/353
[#384]: https://github.com/LiteLDev/LeviLauncher/issues/384

[Unreleased]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.8...HEAD
[1.2.0-beta.8]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.7...v1.2.0-beta.8
[1.2.0-beta.7]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.6...v1.2.0-beta.7
[1.2.0-beta.6]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.5...v1.2.0-beta.6
[1.2.0-beta.5]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.4...v1.2.0-beta.5
[1.2.0-beta.4]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.3...v1.2.0-beta.4
[1.2.0-beta.3]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.2...v1.2.0-beta.3
[1.2.0-beta.2]: https://github.com/LiteLDev/LeviLauncher/compare/v1.2.0-beta.1...v1.2.0-beta.2
[1.2.0-beta.1]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0...v1.2.0-beta.1
[1.1.0]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.7...v1.1.0
[1.1.0-beta.7]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.6...v1.1.0-beta.7
[1.1.0-beta.6]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.5...v1.1.0-beta.6
[1.1.0-beta.5]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.4...v1.1.0-beta.5
[1.1.0-beta.4]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.3...v1.1.0-beta.4
[1.1.0-beta.3]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.2...v1.1.0-beta.3
[1.1.0-beta.2]: https://github.com/LiteLDev/LeviLauncher/compare/v1.1.0-beta.1...v1.1.0-beta.2
[1.1.0-beta.1]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.7...v1.1.0-beta.1
[1.0.7]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.6...v1.0.7
[1.0.6]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.5...v1.0.6
[1.0.5]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.4...v1.0.5
[1.0.4]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.3...v1.0.4
[1.0.3]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.2...v1.0.3
[1.0.2]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/LiteLDev/LeviLauncher/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.13...v1.0.0
[0.3.13]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.12...v0.3.13
[0.3.12]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.11...v0.3.12
[0.3.11]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.10...v0.3.11
[0.3.10]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.8...v0.3.10
[0.3.8]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.7...v0.3.8
[0.3.7]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/LiteLDev/LeviLauncher/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/LiteLDev/LeviLauncher/releases/tag/v0.3.5
