package cartridge

import (
	"encoding/json"
	"fmt"
	"path"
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

// ParseModRef parses "<modId>" or "<modId>:<fileId>".
func ParseModRef(value string) (ModRef, error) {
	mod, file, pinned := strings.Cut(strings.TrimSpace(value), ":")
	var ref ModRef
	var err error
	if ref.ModID, err = positiveID(mod); err != nil {
		return ref, fmt.Errorf("mod %q: %w", value, err)
	}
	if pinned {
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

// PlanMods is a rendered mods declaration: the engine resolves the references to files
// (with dependencies) and installs them into Dir before the preStart hooks.
type PlanMods struct {
	Provider string   `json:"provider"`
	Dir      string   `json:"dir"`
	GameID   int      `json:"gameId,omitempty"`
	Mods     []ModRef `json:"mods"`
}

// renderMods parses the mods settings. A mod listed twice keeps its first entry.
func renderMods(d *Definition, settings map[string]string) ([]PlanMods, error) {
	var out []PlanMods
	for i, mods := range d.Mods {
		plan := PlanMods{Provider: mods.Provider, Dir: mods.Dir, Mods: []ModRef{}}
		if mods.CurseForge != nil {
			plan.GameID = mods.CurseForge.GameID
		}
		entries, err := parseStringList(settings[mods.Setting])
		if err != nil {
			return nil, fmt.Errorf("/mods/%d: setting %s: %w", i, mods.Setting, err)
		}
		if len(entries) > MaxMods {
			return nil, fmt.Errorf("/mods/%d: setting %s: more than %d mods", i, mods.Setting, MaxMods)
		}
		seen := map[int]bool{}
		for _, entry := range entries {
			ref, err := ParseModRef(entry)
			if err != nil {
				return nil, fmt.Errorf("/mods/%d: setting %s: %w", i, mods.Setting, err)
			}
			if !seen[ref.ModID] {
				seen[ref.ModID] = true
				plan.Mods = append(plan.Mods, ref)
			}
		}
		out = append(out, plan)
	}
	return out, nil
}

func (v *validator) checkMods() {
	dirs := map[string]bool{}
	for i, mods := range v.definition.Mods {
		at := fmt.Sprintf("/mods/%d", i)
		v.oneOf(at+"/provider", mods.Provider, ModProviderCurseForge)
		if mods.Provider == ModProviderCurseForge && (mods.CurseForge == nil || mods.CurseForge.GameID <= 0) {
			v.add(at+"/curseforge/gameId", "required for provider curseforge")
		}
		if mods.Provider != ModProviderCurseForge && mods.CurseForge != nil {
			v.add(at+"/curseforge", "only for provider curseforge")
		}
		v.requireSetting(at+"/setting", mods.Setting, SettingStringList)
		if mods.Dir == "" {
			v.add(at+"/dir", "required")
		}
		v.relPath(at+"/dir", mods.Dir)
		if clean := path.Clean(mods.Dir); clean == "." || clean == ".cartridge" || strings.HasPrefix(clean, ".cartridge/") {
			v.add(at+"/dir", "must not be the data directory or inside .cartridge")
		}
		if dirs[mods.Dir] {
			v.add(at+"/dir", "used by another mods entry")
		}
		dirs[mods.Dir] = true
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
