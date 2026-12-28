package integration

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ips-hosting/game-images/cartridge"
)

// rankWord matches the words that the ids and names of ranks and their actions have.
var rankWord = regexp.MustCompile(`(?i)\b(?:admins?|owners?|moderators?|operators?|op|deop|ranks?|roles?|permissions?|promote|demote)\b`)

// CheckRanks returns an error for every action that by its name gives or takes a rank in the game, but does not need
// the permission console. A rank can allow as much as the console, so an action without it would let somebody who may
// only kick players become admin. Only the catalog checks this: a daemon must not refuse an integration for a word.
func CheckRanks(i *Integration) []cartridge.Error {
	var errs []cartridge.Error
	i.eachAction(func(ref string, action *Action, _ *Table) {
		if action.Permission == PermissionConsole {
			return
		}
		texts := []string{action.ID, action.Name.En}
		for _, input := range action.Inputs {
			texts = append(texts, input.ID, input.Name.En)
		}
		if name, _, ok := strings.Cut(strings.TrimPrefix(ref, "lists."), "."); ok && strings.HasPrefix(ref, "lists.") {
			texts = append(texts, name)
			if table := i.table("lists." + name); table != nil && table.Name != nil {
				texts = append(texts, table.Name.En)
			}
		}
		if word := rankWord.FindString(strings.Join(texts, "\n")); word != "" {
			errs = append(errs, cartridge.Error{
				Path:    "/" + strings.ReplaceAll(ref, ".", "/") + "/permission",
				Message: fmt.Sprintf("%q is a word for a rank: an action that gives or takes a rank needs permission: console", word),
			})
		}
	})
	return errs
}
