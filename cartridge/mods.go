package cartridge

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
)

// MaxMods limits the entries of one mods setting.
const MaxMods = 256

// ModRef is one entry of a mods setting: a mod and optionally a pinned file.
type ModRef struct {
	ModID  int `json:"modId"`
	FileID int `json:"fileId,omitempty"` // 0: the newest file
}

// String returns the setting form of the reference.
func (r ModRef) String() string {
	if r.FileID == 0 {
		return strconv.Itoa(r.ModID)
	}
	return strconv.Itoa(r.ModID) + ":" + strconv.Itoa(r.FileID)
}

// ParseModRef parses an entry of a mods setting of a provider: "<modId>" or, for CurseForge, "<modId>:<fileId>".
func ParseModRef(provider string, value string) (ModRef, error) {
	mod, file, pinned := strings.Cut(strings.TrimSpace(value), ":")
	var ref ModRef
	var err error
	if ref.ModID, err = positiveID(mod); err != nil {
		return ref, fmt.Errorf("mod %q: %w", value, err)
	}
	if pinned {
		if provider != ModProviderCurseForge {
			return ref, fmt.Errorf("mod %q: provider %s has no pinned files", value, provider)
		}
		if ref.FileID, err = positiveID(file); err != nil {
			return ref, fmt.Errorf("mod %q: file: %w", value, err)
		}
	}
	return ref, nil
}

func positiveID(value string) (int, error) {
	if value == "" || len(value) > 10 || strings.TrimLeft(value, "0123456789") != "" {
		return 0, fmt.Errorf("expected a numeric id")
	}
	id, err := strconv.Atoi(value)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("expected a positive id")
	}
	return id, nil
}

// WorkshopStashDir is where steamcmd keeps the Steam Workshop items, relative to the data directory. An item lies in
// WorkshopItemDir below it.
const WorkshopStashDir = ".cartridge/mods/" + ModProviderSteamWorkshop

// WorkshopAttempts is how often an engine runs the download stage of Steam Workshop items that are still missing:
// steamcmd times out on big items and continues where it stopped.
const WorkshopAttempts = 5

// WorkshopItemDir returns the directory of a downloaded Steam Workshop item, relative to the data directory.
func WorkshopItemDir(appID int, itemID int) string {
	return path.Join(WorkshopStashDir, "steamapps", "workshop", "content", strconv.Itoa(appID), strconv.Itoa(itemID))
}

// PlanMods is a rendered mods declaration. The engine installs the mods into Dir before the preStart hooks:
//   - curseforge: it resolves the references to files (with dependencies) and downloads them;
//   - steamworkshop: it runs Stage (steamcmd, missing when no item is listed) and links the items (mods.LinkWorkshop).
type PlanMods struct {
	Provider string `json:"provider"`
	Dir      string `json:"dir"`
	// GameID is the CurseForge game.
	GameID int `json:"gameId,omitempty"`
	// AppID is the Steam Workshop app.
	AppID int      `json:"appId,omitempty"`
	Mods  []ModRef `json:"mods"`
	// Stage downloads the Steam Workshop items. Engines run it like a steamcmd install stage, again with
	// Steamcmd.WorkshopItems reduced to mods.RetryWorkshopItems, at most WorkshopAttempts runs in total.
	Stage *PlanStage `json:"stage,omitempty"`
	// Skipped lists the entries that are no mod reference (curseforge) or exceed MaxMods, with the reason. Engines log
	// them as warnings; the server starts with the other mods.
	Skipped []string `json:"skipped,omitempty"`
}

// renderMods parses the mods settings. A mod listed twice keeps its first entry.
func renderMods(d *Definition, values Values, settings map[string]string) ([]PlanMods, error) {
	var out []PlanMods
	for i, mods := range d.Mods {
		plan := PlanMods{Provider: mods.Provider, Dir: mods.Dir, Mods: []ModRef{}}
		if mods.CurseForge != nil {
			plan.GameID = mods.CurseForge.GameID
		}
		workshop := mods.Provider == ModProviderSteamWorkshop
		seen := map[int]bool{}
		for _, key := range mods.Settings {
			entries, err := parseStringList(settings[key])
			if err != nil {
				return nil, fmt.Errorf("/mods/%d: setting %s: %w", i, key, err)
			}
			for _, entry := range entries {
				ref, err := ParseModRef(mods.Provider, entry)
				// Other entries of a workshop setting are folders of the user's own mods. Only the exact id counts: the
				// game gets the entry as written, so " 12 " or "012" would be linked under another name than it loads.
				if workshop && (err != nil || ref.String() != entry) {
					continue
				}
				// A mistyped entry must not keep the server offline (the value of a STRINGLIST has no rule per entry
				// that the panel could check): it is skipped with a warning, like a mod that CurseForge does not know.
				if err != nil {
					plan.Skipped = append(plan.Skipped, fmt.Sprintf("setting %s: %v", key, err))
					continue
				}
				if seen[ref.ModID] {
					continue
				}
				if len(plan.Mods) == MaxMods {
					plan.Skipped = append(plan.Skipped, fmt.Sprintf("setting %s: mod %q: more than %d mods", key, entry, MaxMods))
					continue
				}
				seen[ref.ModID] = true
				plan.Mods = append(plan.Mods, ref)
			}
		}
		if workshop && mods.SteamWorkshop != nil {
			plan.AppID = mods.SteamWorkshop.AppID
			if len(plan.Mods) > 0 {
				plan.Stage = workshopStage(d, values, mods.SteamWorkshop, plan.Mods)
			}
		}
		out = append(out, plan)
	}
	return out, nil
}

// workshopStage is the steamcmd stage that downloads Steam Workshop items into WorkshopStashDir.
func workshopStage(d *Definition, values Values, workshop *SteamWorkshopMods, mods []ModRef) *PlanStage {
	env := baseEnv(d, values)
	env["HOME"] = SteamHomePath
	items := make([]int, len(mods))
	for i, ref := range mods {
		items[i] = ref.ModID
	}
	return &PlanStage{
		Kind: StageSteamcmd, Image: DefaultInstallerImage, Env: env, WorkingDir: d.Run.DataPath,
		Command: []string{"steamcmd", "+runscript", SteamcmdRunscriptPath},
		Steamcmd: &SteamcmdStage{
			AppID: workshop.AppID, Dir: path.Join(d.Run.DataPath, WorkshopStashDir), Login: workshop.Login, WorkshopItems: items,
		},
	}
}

func (v *validator) checkMods() {
	dirs := map[string]bool{}
	settings := map[string]bool{}
	workshopApps := map[int]bool{}
	for i, mods := range v.definition.Mods {
		at := fmt.Sprintf("/mods/%d", i)
		v.oneOf(at+"/provider", mods.Provider, ModProviderCurseForge, ModProviderSteamWorkshop)
		if mods.Provider == ModProviderCurseForge && (mods.CurseForge == nil || mods.CurseForge.GameID <= 0) {
			v.add(at+"/curseforge/gameId", "required for provider curseforge")
		}
		if mods.Provider != ModProviderCurseForge && mods.CurseForge != nil {
			v.add(at+"/curseforge", "only for provider curseforge")
		}
		if mods.Provider != ModProviderSteamWorkshop && mods.SteamWorkshop != nil {
			v.add(at+"/steamworkshop", "only for provider steamworkshop")
		}
		if mods.Provider == ModProviderSteamWorkshop {
			if mods.SteamWorkshop == nil || mods.SteamWorkshop.AppID <= 0 {
				v.add(at+"/steamworkshop/appId", "required for provider steamworkshop")
			} else {
				v.oneOf(at+"/steamworkshop/login", mods.SteamWorkshop.Login, LoginAnonymous, LoginHost)
				// The downloads of an app are shared: a second entry would remove the items of the first one.
				if workshopApps[mods.SteamWorkshop.AppID] {
					v.add(at+"/steamworkshop/appId", "used by another mods entry")
				}
				workshopApps[mods.SteamWorkshop.AppID] = true
			}
			// The items are downloaded with steamcmd, which only images of steamcmd games contain.
			if !slices.ContainsFunc(v.definition.Install, func(s InstallStage) bool { return s.Kind == StageSteamcmd }) {
				v.add(at+"/provider", "provider steamworkshop needs a steamcmd install stage")
			}
		}
		if len(mods.Settings) == 0 {
			v.add(at+"/settings", "required")
		}
		for j, key := range mods.Settings {
			v.requireSetting(fmt.Sprintf("%s/settings/%d", at, j), key, SettingStringList)
			if settings[key] {
				v.add(fmt.Sprintf("%s/settings/%d", at, j), "used by another mods entry")
			}
			settings[key] = true
		}
		if mods.Dir == "" {
			v.add(at+"/dir", "required")
		}
		v.relPath(at+"/dir", mods.Dir)
		if clean := path.Clean(mods.Dir); clean == "." || clean == ".cartridge" || strings.HasPrefix(clean, ".cartridge/") {
			v.add(at+"/dir", "must not be the data directory or inside .cartridge")
		}
		// Compared clean: "mods" and "./mods/" are the same directory, whose managed links each entry would remove.
		if dirs[path.Clean(mods.Dir)] {
			v.add(at+"/dir", "used by another mods entry")
		}
		dirs[path.Clean(mods.Dir)] = true
	}
}

// parseStringList parses a STRINGLIST value (JSON array of strings); empty is an empty list.
func parseStringList(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var list []string
	if err := json.Unmarshal([]byte(value), &list); err != nil {
		return nil, fmt.Errorf("not a valid string list: %w", err)
	}
	return list, nil
}
