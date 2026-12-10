package cli

// player options get / player options set: a player's options.txt.

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/liteldev/LeviLauncher/internal/gameoptions"
)

func init() {
	Register(&Command{
		Path:    "player options",
		Summary: "show or change a player's game options (options.txt)",
		Args:    "get [<key>...] | set <key>=<value>...",
		Description: `The player's options.txt (on UWP, the instance's).

get prints its lines, or only the given keys; with one key it prints just the
value. set changes keys, adding those the file does not have; the file
before the change is saved as options.txt.backup. set is refused while
Minecraft is running on this data, which would overwrite the file when it
exits.`,
		Examples: []string{
			"player options get",
			"player options get gfx_vsync -p Steve",
			"player options set gfx_vsync=0 gfx_max_framerate=0",
		},
		MinArgs: 1, MaxArgs: Unlimited,
		Run: runPlayerOptions,
	})
}

func runPlayerOptions(c *Ctx) error {
	action := strings.ToLower(c.Arg(0))
	c.Args = c.Args[1:]
	switch action {
	case "get":
		return runPlayerOptionsGet(c)
	case "set":
		if len(c.Args) == 0 {
			return UsageError("set needs at least one <key>=<value>").WithHint("%s player options set gfx_vsync=0", ProgramName)
		}
		return runPlayerOptionsSet(c)
	}
	return UsageError("expected get or set, got %q", action).WithHint("%s player options get", ProgramName)
}

type playerOptionsDoc struct {
	Player  string              `json:"player,omitempty"`
	Path    string              `json:"path"`
	Options []gameoptions.Entry `json:"options"`
}

// playerOptionsPath is the options.txt of the instance and player of c.
func playerOptionsPath(c *Ctx) (Instance, string, string, error) {
	inst, err := c.ResolveInstance("")
	if err != nil {
		return Instance{}, "", "", err
	}
	player, err := c.ResolvePlayer(inst)
	if err != nil {
		return Instance{}, "", "", err
	}
	dir := contentPlayerDir(contentRoots(inst), player.ID, "minecraftpe")
	if dir == "" {
		return Instance{}, "", "", Errorf(ExitFailure, "ERR_OPTIONS_NOT_FOUND", "cannot locate the options of instance %s", inst.Name)
	}
	path := filepath.Join(dir, gameoptions.FileName)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Instance{}, "", "", Errorf(ExitNotFound, "ERR_OPTIONS_NOT_FOUND",
				"%s has no options.txt yet; it appears after the game is started", contentFirstNonEmpty(player.ID, inst.Name))
		}
		return Instance{}, "", "", Errorf(ExitFailure, "ERR_READ_FILE", "cannot read %s: %v", path, err)
	}
	return inst, player.ID, path, nil
}

func runPlayerOptionsGet(c *Ctx) error {
	_, player, path, err := playerOptionsPath(c)
	if err != nil {
		return err
	}
	entries, err := gameoptions.Read(path)
	if err != nil {
		return Errorf(ExitFailure, "ERR_READ_FILE", "cannot read %s: %v", path, err)
	}
	if len(c.Args) > 0 {
		byKey := map[string]gameoptions.Entry{}
		for _, e := range entries {
			byKey[e.Key] = e
		}
		var picked []gameoptions.Entry
		for _, k := range c.Args {
			e, ok := byKey[k]
			if !ok {
				return Errorf(ExitNotFound, "ERR_OPTION_NOT_FOUND", "options.txt has no key %q", k)
			}
			picked = append(picked, e)
		}
		entries = picked
	}
	if entries == nil {
		entries = []gameoptions.Entry{}
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.Key
	}
	return c.Render(playerOptionsDoc{Player: player, Path: path, Options: entries}, ids, func(w io.Writer) error {
		if len(c.Args) == 1 && len(entries) == 1 {
			_, err := io.WriteString(w, entries[0].Value+"\n")
			return err
		}
		rows := make([][]string, len(entries))
		for i, e := range entries {
			rows[i] = []string{e.Key, e.Value}
		}
		return Table(w, []string{"KEY", "VALUE"}, rows)
	})
}

func runPlayerOptionsSet(c *Ctx) error {
	set := map[string]string{}
	var keys []string
	for _, a := range c.Args {
		key, value, ok := strings.Cut(a, "=")
		if !ok || key == "" {
			return UsageError("expected <key>=<value>, got %q", a).WithHint("%s player options set gfx_vsync=0", ProgramName)
		}
		if err := gameoptions.Validate(key, value); err != nil {
			return UsageError("invalid option %q: a key holds no ':' and neither holds a line break", a).withCode("ERR_OPTIONS_INVALID")
		}
		if _, dup := set[key]; !dup {
			keys = append(keys, key)
		}
		set[key] = value
	}
	inst, player, path, err := playerOptionsPath(c)
	if err != nil {
		return err
	}
	if err := contentEnsureStopped(inst, "game options"); err != nil {
		return err
	}
	if err := gameoptions.Write(path, set); err != nil {
		return Errorf(ExitFailure, "ERR_WRITE_FILE", "cannot write %s: %v", path, err)
	}
	entries := make([]gameoptions.Entry, len(keys))
	for i, k := range keys {
		entries[i] = gameoptions.Entry{Key: k, Value: set[k]}
	}
	return c.Render(playerOptionsDoc{Player: player, Path: path, Options: entries}, keys, func(w io.Writer) error {
		for _, e := range entries {
			if _, err := io.WriteString(w, "set "+e.Key+" to "+e.Value+"\n"); err != nil {
				return err
			}
		}
		return nil
	})
}
