package liphost

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"

	lipcatalog "github.com/LiteLDev/lip/sdk/go/catalog"
	"github.com/LiteLDev/lip/sdk/go/host"
	"github.com/LiteLDev/lip/sdk/go/ids"
	"github.com/LiteLDev/lip/sdk/go/versions"
)

type staticTransport struct {
	body []byte
}

func (t staticTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(t.body)),
		Request:    req,
	}, nil
}

// LoaderListFromDB builds a lip SDK *catalog.LoaderList from a game->loaders
// map (e.g. FetchLeviLaminaVersionDB or test fixtures) using the public
// catalog.CatalogClient.LoaderList API.
func LoaderListFromDB(db map[string][]string) *lipcatalog.LoaderList {
	if len(db) == 0 {
		return nil
	}
	byVer := map[string][]string{}
	var verList []string
	for game, lls := range db {
		g := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(game), "v"), "V")
		if g == "" {
			continue
		}
		for _, ll := range lls {
			v := strings.TrimSpace(ll)
			if v == "" {
				continue
			}
			if _, seen := byVer[v]; !seen {
				verList = append(verList, v)
			}
			byVer[v] = append(byVer[v], g)
		}
	}
	sort.SliceStable(verList, func(i, j int) bool {
		return versions.Compare(strings.TrimPrefix(verList[i], "v"), strings.TrimPrefix(verList[j], "v")) > 0
	})
	type buildObj struct {
		Client []string `json:"client"`
	}
	type verObj struct {
		Version string   `json:"version"`
		Builds  buildObj `json:"builds"`
	}
	doc := struct {
		ID       string   `json:"id"`
		Versions []verObj `json:"versions"`
	}{
		ID:       "github.com/LiteLDev/LeviLamina",
		Versions: make([]verObj, 0, len(verList)),
	}
	for _, v := range verList {
		doc.Versions = append(doc.Versions, verObj{
			Version: v,
			Builds:  buildObj{Client: byVer[v]},
		})
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return nil
	}
	env := environment{
		cacheDir:  "",
		transport: staticTransport{body: data},
	}
	// Empty cacheDir avoids disk writes; staticTransport serves the JSON in memory.
	client := lipcatalog.Open(
		lipcatalog.CatalogOptions{Side: "client", Platform: HostPlatform()},
		host.Host{Environment: noCacheEnv{env}},
	)
	list, err := client.LoaderList(context.Background())
	if err != nil {
		return nil
	}
	return list
}

type noCacheEnv struct{ environment }

func (noCacheEnv) CacheDir() string { return "" }

// DetailVariants extracts offered catalog.Variants from a Detail for side and
// platform so callers with a single Detail can call catalog.Decide without
// loading the whole index.
func DetailVariants(d *lipcatalog.Detail, side, platform string) []lipcatalog.Variant {
	if d == nil {
		return nil
	}
	id := strings.TrimSpace(d.ID)
	var names []string
	seen := map[string]bool{}
	for _, ver := range d.Versions {
		for _, n := range lipcatalog.OfferedVariants(ver, side, platform) {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	var out []lipcatalog.Variant
	for _, key := range names {
		v := lipcatalog.Variant{
			Key:             key,
			PackageArgument: ids.Identity(id, key),
		}
		seenVer := map[string]bool{}
		for _, ver := range d.Versions {
			vs := strings.TrimSpace(ver.Version)
			if vs == "" || seenVer[vs] {
				continue
			}
			vv := lipcatalog.VariantVersion{
				Version:    vs,
				Prerelease: versions.IsPrerelease(vs),
				Deps:       map[string]string{},
			}
			if side == "client" && ver.Games != nil && len(ver.Games.Client) > 0 {
				vv.Games = append([]string(nil), ver.Games.Client...)
			} else if side == "server" && ver.Games != nil && len(ver.Games.Server) > 0 {
				vv.Games = append([]string(nil), ver.Games.Server...)
			}
			matched := false
			for _, e := range ver.Variants[key] {
				if e.Side != side || (platform != "" && !strings.EqualFold(e.Platform, platform)) {
					continue
				}
				matched = true
				for k, rng := range e.Deps {
					rng = strings.TrimSpace(rng)
					if rng == "" {
						continue
					}
					ck, err := ids.ClassifyDependency(k, rng)
					if err != nil {
						continue
					}
					switch ck.Kind {
					case "fake":
						if k == "@modpack" {
							vv.Modpack = true
						}
					case "ignored":
					case "virtual":
						vv.GameRanges = append(vv.GameRanges, rng)
					default:
						vv.Deps[ck.Expanded] = rng
						if ck.ID != nil && strings.EqualFold(*ck.ID, "github.com/LiteLDev/LeviLamina") {
							vv.LoaderRanges = append(vv.LoaderRanges, rng)
						}
					}
				}
			}
			if !matched {
				continue
			}
			seenVer[vs] = true
			v.Versions = append(v.Versions, vv)
		}
		if len(v.Versions) > 0 {
			out = append(out, v)
		}
	}
	return out
}

// ParseGameBuilds parses string game versions into versions.GameVersion slices
// for catalog.FindSetupTarget.
func ParseGameBuilds(builds []string) []versions.GameVersion {
	out := make([]versions.GameVersion, 0, len(builds))
	for _, b := range builds {
		if gv, ok := versions.ParseGame(b); ok {
			out = append(out, gv)
		}
	}
	return out
}
