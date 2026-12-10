package engine

import (
	"strings"
	"testing"

	"github.com/liteldev/LeviLauncher/internal/pkgcore/pkgmodel"
)

// Tests of the client game (lip-package(7), "The client game"): a virtual
// package that the game of the instance satisfies, never read from a
// repository.

const gameModID = "example.com/gamemod"

// newClientGameHarness is a client workspace of an instance of the game
// version game ("" for unknown).
func newClientGameHarness(t *testing.T, game string) *harness {
	h := newHarness(t)
	h.side = pkgmodel.SideClient
	h.restart()
	h.e.opts.GameVersion = game
	return h
}

// addGameMod tags a version of a mod that depends on the client game with
// the range gameRange.
func (h *harness) addGameMod(version, gameRange string) {
	h.addTag(gameModID, version, "lip.toml", pkgJSONFor(gameModID, version, pkgmodel.SideClient,
		`"deps": { "`+pkgmodel.ClientGameID+`": "`+gameRange+`" }, `+selfAsset("m.txt", "mods/m.txt")),
		"m.txt", "mod "+version)
}

// readClientGame reports whether a repository of the client game was read.
func (h *harness) readClientGame() bool {
	h.git.mu.Lock()
	defer h.git.mu.Unlock()
	for _, r := range h.git.listedRefs {
		if strings.Contains(strings.ToLower(r), "liteldev/minecraft") {
			return true
		}
	}
	return false
}

func TestClientGameSatisfiedByTheInstance(t *testing.T) {
	h := newClientGameHarness(t, "1.21.50.07")
	h.addGameMod("1.0.0", ">=1.21.50 <1.21.60")
	h.addGameMod("2.0.0", "1.21.60")
	h.must(h.install(gameModID))
	if got := h.summary(); len(got) != 1 || !strings.Contains(got[0], gameModID+"@1.0.0") {
		t.Fatalf("installed %v, want only %s 1.0.0", got, gameModID)
	}
	if h.read("mods/m.txt") != "mod 1.0.0" {
		t.Fatalf("mods/m.txt = %q", h.read("mods/m.txt"))
	}
	if h.readClientGame() {
		t.Fatal("the client game was read from a repository")
	}
}

func TestClientGamePatchVersion(t *testing.T) {
	h := newClientGameHarness(t, "1.21.50.07")
	h.addGameMod("1.0.0", "1.21.50-patch.7")
	h.must(h.install(gameModID))

	h = newClientGameHarness(t, "1.21.50.08")
	h.addGameMod("1.0.0", "1.21.50-patch.7")
	if err := h.install(gameModID); err == nil {
		t.Fatal("installed a mod for another patch of the game")
	}
}

func TestClientGameRejectsAnotherGame(t *testing.T) {
	h := newClientGameHarness(t, "1.21.50.07")
	h.addGameMod("2.0.0", "1.21.60")
	err := h.install(gameModID)
	if err == nil {
		t.Fatal("installed a mod for another game")
	}
	if text := FormatError(err); !strings.Contains(text, "needs Minecraft 1.21.60") ||
		!strings.Contains(text, "has Minecraft 1.21.50") {
		t.Fatalf("error %q does not name the games", text)
	}
	if h.hasLock() && len(h.packages()) > 0 {
		t.Fatalf("installed %v", h.summary())
	}
	if h.readClientGame() {
		t.Fatal("the client game was read from a repository")
	}
}

func TestClientGameUnknownGameSatisfiesEveryRange(t *testing.T) {
	h := newClientGameHarness(t, "")
	h.addGameMod("1.0.0", "1.21.50")
	h.addGameMod("2.0.0", "1.21.60")
	h.must(h.install(gameModID))
	if h.read("mods/m.txt") != "mod 2.0.0" {
		t.Fatalf("mods/m.txt = %q, want the newest version", h.read("mods/m.txt"))
	}
}

func TestClientGameIsNotInstalledAsAPackage(t *testing.T) {
	h := newClientGameHarness(t, "1.21.50.07")
	err := h.install("github.com/liteldev/MINECRAFT")
	if err == nil {
		t.Fatal("installed the client game")
	}
	if text := FormatError(err); !strings.Contains(text, "virtual package") {
		t.Fatalf("error %q does not say the client game is virtual", text)
	}
	if h.readClientGame() {
		t.Fatal("the client game was read from a repository")
	}
}
