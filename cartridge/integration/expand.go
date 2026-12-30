package integration

import (
	"slices"
	"strings"
)

// Ids of the actions that expand creates.
const (
	ActionAdd    = "add"
	ActionRemove = "remove"
	ActionSelect = "select"
)

// expand replaces the short forms of integration.yaml by what they mean, so that every reader of the generated file
// only knows the long form: a list with file gets its read and the actions add and remove, active.select the action
// select. It also sets Action.Live. Expanding an expanded integration changes nothing.
func (i *Integration) expand() {
	i.eachTable(func(ref string, table *Table) {
		if table.File != nil {
			i.expandFile(ref, table)
		}
		if table.Active != nil && table.Active.Select {
			table.Actions = append([]Action{{
				ID:         ActionSelect,
				Name:       Text{De: "Verwenden", En: "Use"},
				Icon:       "play",
				Confirm:    &Text{De: "Der Server lädt danach diese Auswahl.", En: "The server loads this selection then."},
				Permission: PermissionWorld,
				Settings:   map[string]string{table.Active.Setting: "{{ row.id }}"},
				Restart:    true,
			}}, table.Actions...)
			table.Active = &ActiveRow{Setting: table.Active.Setting}
		}
	})
	i.eachAction(func(_ string, action *Action, _ *Table) {
		action.Live = slices.ContainsFunc(action.Run, Step.live)
	})
}

func (i *Integration) expandFile(ref string, table *Table) {
	file := table.File
	name := ref[strings.LastIndex(ref, ".")+1:]
	read := "file" + strings.ToUpper(name[:1]) + name[1:]
	if i.Reads == nil {
		i.Reads = map[string]Read{}
	}
	i.Reads[read] = Read{File: &FileRead{Path: file.Path}, Parse: &Parser{Format: FormatLines, Comment: file.Comment, Section: file.Section, Prefix: file.Prefix}}
	table.From = Strings{read + ".list"}

	var reload []Step
	if file.Reload != "" {
		reload = []Step{{Console: file.Reload, OnlyRunning: true}}
	}
	entry := file.Entry
	entry.ID = "entry"
	table.Add = &Action{
		Name:       Text{De: "Hinzufügen", En: "Add"},
		Icon:       "add",
		Inputs:     []Input{entry},
		Permission: file.Permission,
		Run:        append([]Step{{ListFile: &ListFileStep{Path: file.Path, Comment: file.Comment, Section: file.Section, Prefix: file.Prefix, Add: "{{ input.entry }}"}}}, reload...),
	}
	table.Actions = append(table.Actions, Action{
		ID:         ActionRemove,
		Name:       Text{De: "Entfernen", En: "Remove"},
		Icon:       "remove",
		Permission: file.Permission,
		Run:        append([]Step{{ListFile: &ListFileStep{Path: file.Path, Comment: file.Comment, Section: file.Section, Prefix: file.Prefix, Remove: "{{ row.id }}"}}}, reload...),
	})
	table.File = nil
}

// live reports whether the step needs a running server.
func (s Step) live() bool {
	return s.Console != "" && !s.OnlyRunning || s.ConsoleCheck != nil || s.HTTP != nil || s.Rcon != nil
}

// eachTable calls f for every table with its reference: players, worlds, backups, lists.<id>, tables.<id>.
func (i *Integration) eachTable(f func(ref string, table *Table)) {
	if i.Players != nil {
		f("players", i.Players)
	}
	for n := range i.Lists {
		f("lists."+i.Lists[n].ID, &i.Lists[n])
	}
	if i.Worlds != nil {
		f("worlds", i.Worlds)
	}
	if i.Backups != nil {
		f("backups", i.Backups)
	}
	for n := range i.Tables {
		f("tables."+i.Tables[n].ID, &i.Tables[n])
	}
}

// table returns the table with the reference, nil when there is none.
func (i *Integration) table(ref string) *Table {
	var found *Table
	i.eachTable(func(r string, table *Table) {
		if r == ref {
			found = table
		}
	})
	return found
}

// eachAction calls f for every action with its reference: actions.<id>, <table>.<id>, <table>.add and setup.<id>. row
// is the table of an action of a row.
func (i *Integration) eachAction(f func(ref string, action *Action, row *Table)) {
	i.eachTable(func(ref string, table *Table) {
		if table.Add != nil {
			f(ref+"."+ActionAdd, table.Add, nil)
		}
		for n := range table.Actions {
			f(ref+"."+table.Actions[n].ID, &table.Actions[n], table)
		}
	})
	for n := range i.Actions {
		f("actions."+i.Actions[n].ID, &i.Actions[n], nil)
	}
	for n := range i.Setup {
		if i.Setup[n].Action != nil {
			f("setup."+i.Setup[n].ID, i.Setup[n].Action, nil)
		}
	}
}

// Action returns the action with the reference and, for an action of a row, the reference of its table.
func (i *Integration) Action(ref string) (action *Action, table string, ok bool) {
	i.eachAction(func(r string, a *Action, row *Table) {
		if r == ref && !ok {
			action, ok = a, true
			if row != nil {
				table = strings.TrimSuffix(r, "."+a.ID)
			}
		}
	})
	return action, table, ok
}
