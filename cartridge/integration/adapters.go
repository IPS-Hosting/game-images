package integration

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// adapters parse the text formats that a regular expression in YAML cannot read well. A format belongs here when
// several games use it or when its fields move; everything else is a regex parser of the game.
var adapters = map[string]func(text string) (any, error){
	"source-status":    parseSourceStatus,
	"source-stats":     parseSourceStats,
	"battleye-players": parseBattlEyePlayers,
	"minecraft-list":   parseMinecraftList,
	"csv":              parseCSV,
}

var (
	errNoAnswer    = errors.New("the game gave no answer")
	errMissingFile = errors.New("the file does not exist")
)

// maxValues limits the values of a document. A document stays in memory, and one of many small values needs far more of
// it than its text, which the customer can write.
const maxValues = 100_000

// parse turns the answer of a read into a document.
func (p *Parser) parse(data []byte) (any, error) {
	document, err := p.parseFormat(data)
	if err != nil {
		return nil, err
	}
	if countValues(document) > maxValues {
		return nil, fmt.Errorf("more than %d values", maxValues)
	}
	return document, nil
}

func countValues(document any) int {
	count := 1
	switch node := document.(type) {
	case map[string]any:
		for _, value := range node {
			count += countValues(value)
		}
	case []any:
		for _, value := range node {
			count += countValues(value)
		}
	}
	return count
}

func (p *Parser) parseFormat(data []byte) (any, error) {
	format := FormatJSON
	if p != nil {
		format = p.Format
	}
	text := strings.ReplaceAll(strings.ToValidUTF8(string(data), ""), "\r\n", "\n")
	switch format {
	case FormatJSON:
		document, err := parseJSON(data)
		if err != nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		return document, nil
	case FormatText:
		return map[string]any{"text": strings.TrimSpace(text)}, nil
	case FormatLines:
		list := []any{}
		lines := strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n")
		from, to := sectionLines(lines, p.Section)
		for _, line := range lines[from:to] {
			if entry := lineEntry(line, p.Comment, p.Prefix); entry != "" {
				list = append(list, entry)
			}
		}
		return map[string]any{"list": list}, nil
	case FormatINI:
		return parseINI(text), nil
	case FormatRegex:
		re, err := regexp.Compile(p.Pattern)
		if err != nil {
			return nil, err
		}
		if !p.Each {
			match := re.FindStringSubmatch(text)
			if match == nil {
				return nil, errors.New("the pattern does not match the answer")
			}
			return groups(re, match), nil
		}
		list := []any{}
		for _, match := range re.FindAllStringSubmatch(text, maxRows) {
			list = append(list, groups(re, match))
		}
		return map[string]any{"list": list}, nil
	}
	adapter, ok := adapters[format]
	if !ok {
		return nil, fmt.Errorf("unknown format %q", format)
	}
	return adapter(text)
}

// parseJSON is json.Unmarshal without the loss of long integers: ids such as a Steam ID do not fit into a float64 and
// become text.
func parseJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the document")
	}
	return plainNumbers(document), nil
}

func plainNumbers(document any) any {
	switch node := document.(type) {
	case map[string]any:
		for key, value := range node {
			node[key] = plainNumbers(value)
		}
	case []any:
		for n, value := range node {
			node[n] = plainNumbers(value)
		}
	case json.Number:
		if n, err := node.Int64(); err == nil && (n > 1<<53 || n < -1<<53) {
			return node.String()
		}
		if _, err := strconv.ParseUint(node.String(), 10, 64); err == nil && len(node) > 18 {
			return node.String()
		}
		n, err := node.Float64()
		if err != nil {
			return node.String()
		}
		return n
	}
	return document
}

// sectionLines returns the range of the lines after the header of the section, all lines without a section. The range
// is empty at the end of the file when the section is missing.
func sectionLines(lines []string, section string) (from int, to int) {
	if section == "" {
		return 0, len(lines)
	}
	header := func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "[") }
	at := slices.IndexFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "["+section+"]" })
	if at < 0 {
		return len(lines), len(lines)
	}
	if next := slices.IndexFunc(lines[at+1:], header); next >= 0 {
		return at + 1, at + 1 + next
	}
	return at + 1, len(lines)
}

// lineEntry returns the entry of a line of a list file without its prefix and comment, "" when it has none.
func lineEntry(line string, comment string, prefix string) string {
	if comment != "" {
		if at := strings.Index(line, comment); at >= 0 {
			line = line[:at]
		}
	}
	line, ok := strings.CutPrefix(strings.TrimSpace(line), prefix)
	if !ok {
		return ""
	}
	return strings.TrimSpace(line)
}

func groups(re *regexp.Regexp, match []string) map[string]any {
	document := map[string]any{}
	for n, name := range re.SubexpNames() {
		if name != "" && match[n] != "" {
			document[name] = strings.TrimSpace(match[n])
		}
	}
	return document
}

// parseINI returns the keys by section; keys before the first section are at the top.
func parseINI(text string) any {
	document := map[string]any{}
	section := document
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line[0] == '[' && strings.HasSuffix(line, "]") {
			name := line[1 : len(line)-1]
			if existing, ok := document[name].(map[string]any); ok {
				section = existing
			} else {
				section = map[string]any{}
				document[name] = section
			}
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok {
			section[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return document
}

// parseCSV reads comma separated values with a header line (ShowPlayers of several games). A comma in a name cannot
// be told apart, so surplus values belong to the first column.
func parseCSV(text string) (any, error) {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	header := strings.Split(lines[0], ",")
	if len(header) < 2 {
		return nil, errNoAnswer
	}
	list := []any{}
	for _, line := range lines[1:] {
		values := strings.Split(strings.TrimSpace(line), ",")
		if len(values) < len(header) {
			continue
		}
		surplus := len(values) - len(header)
		values = append([]string{strings.Join(values[:surplus+1], ",")}, values[surplus+1:]...)
		row := map[string]any{}
		for n, name := range header {
			row[strings.TrimSpace(name)] = strings.TrimSpace(values[n])
		}
		list = append(list, row)
	}
	return map[string]any{"list": list}, nil
}

var (
	statusHeader = regexp.MustCompile(`^(hostname|version|map|players|udp/ip|os|type)\s*:\s*(.*)$`)
	// Source 1: # userid "name" uniqueid connected ping loss state [rate] [adr]
	statusPlayer = regexp.MustCompile(`^#\s*(\d+)\s+(?:\d+\s+)?"(.*)"\s+(\S+)\s+(?:([\d:]+)\s+(\d+)\s+(\d+)\s+(\S+)|(\S+))`)
	// Counter-Strike 2: id time ping loss state rate adr name, without the Steam id.
	statusPlayer2 = regexp.MustCompile(`^\s*(\d+)\s+([\d:]+)\s+(\d+)\s+(\d+)\s+(\w+)\s+(\d+)\s+(?:(\S+)\s+)?'(.*)'\s*$`)
	statusCounts  = regexp.MustCompile(`(\d+) humans?, (\d+) bots? \((\d+)(?:/\d+)? max\)`)
	statusMap2    = regexp.MustCompile(`^loaded spawngroup\(\s*1\)\s*:\s*SV:\s*\[1:\s*([^|\s]+)`)
)

// parseSourceStatus reads the command status of Source engine games. Addresses of players are left out.
func parseSourceStatus(text string) (any, error) {
	document := map[string]any{}
	players := []any{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		if match := statusHeader.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			value := match[2]
			switch match[1] {
			case "map":
				value, _, _ = strings.Cut(value, " ")
			case "players":
				if counts := statusCounts.FindStringSubmatch(value); counts != nil {
					document["humans"], document["bots"], document["max"] = number(counts[1]), number(counts[2]), number(counts[3])
				}
				continue
			case "udp/ip":
				continue
			}
			document[match[1]] = value
			continue
		}
		if match := statusMap2.FindStringSubmatch(line); match != nil {
			document["map"] = match[1]
			continue
		}
		if match := statusPlayer.FindStringSubmatch(line); match != nil {
			if match[3] == "BOT" || match[4] == "" {
				continue
			}
			players = append(players, map[string]any{
				"session": match[1], "name": match[2], "id": match[3], "connected": clockSeconds(match[4]),
				"ping": number(match[5]), "loss": number(match[6]), "state": match[7],
			})
			continue
		}
		if match := statusPlayer2.FindStringSubmatch(line); match != nil && match[5] != "challenging" {
			if match[2] == "" || match[8] == "" || match[7] == "" {
				continue
			}
			players = append(players, map[string]any{
				// The game gives a number to the next player when its owner left: the name is part of the id.
				"session": match[1], "name": match[8], "id": match[1] + ":" + match[8], "connected": clockSeconds(match[2]),
				"ping": number(match[3]), "loss": number(match[4]), "state": match[5],
			})
		}
	}
	if len(document) == 0 {
		return nil, errNoAnswer
	}
	document["players"] = players
	return document, nil
}

// clockSeconds turns 1:02:03 into seconds.
func clockSeconds(value string) float64 {
	seconds := 0
	for _, part := range strings.Split(value, ":") {
		n, _ := strconv.Atoi(part)
		seconds = seconds*60 + n
	}
	return float64(seconds)
}

func number(value string) any {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return nil
	}
	return n
}

// parseSourceStats reads the command stats of Source engine games: a header line and a line of numbers below it. The
// columns differ between the games, so they are found by their names.
func parseSourceStats(text string) (any, error) {
	names := map[string]string{
		"CPU": "cpu", "In_(KB/s)": "in", "Out_(KB/s)": "out", "In": "in", "Out": "out", "Uptime": "uptime",
		"Map_changes": "mapChanges", "FPS": "fps", "Players": "players", "Connects": "connects",
	}
	scanner := bufio.NewScanner(strings.NewReader(text))
	var header []string
	for scanner.Scan() {
		line := strings.ReplaceAll(scanner.Text(), "Map changes", "Map_changes")
		line = strings.NewReplacer("In (KB/s)", "In_(KB/s)", "Out (KB/s)", "Out_(KB/s)").Replace(line)
		fields := strings.Fields(line)
		if len(fields) > 3 && fields[0] == "CPU" {
			header = fields
			continue
		}
		if header == nil || len(fields) < len(header) {
			continue
		}
		document := map[string]any{}
		for n, name := range header {
			if key, ok := names[name]; ok {
				document[key] = number(fields[n])
			}
		}
		if document["fps"] == nil {
			return nil, errNoAnswer
		}
		return document, nil
	}
	return nil, errNoAnswer
}

var battlEyePlayer = regexp.MustCompile(`(?m)^(\d+)\s+\S+:\d+\s+(-?\d+)\s+([0-9a-fA-F]{32})\((OK|\?)\)\s+(.+?)(\s+\(Lobby\))?\s*$`)

// parseBattlEyePlayers reads the command players of BattlEye RCon. Addresses of players are left out.
func parseBattlEyePlayers(text string) (any, error) {
	players := []any{}
	for _, match := range battlEyePlayer.FindAllStringSubmatch(text, maxRows) {
		players = append(players, map[string]any{
			"session": match[1], "ping": number(match[2]), "id": strings.ToLower(match[3]), "name": match[5], "lobby": match[6] != "",
		})
	}
	if len(players) == 0 && !strings.Contains(text, "players in total") {
		return nil, errNoAnswer
	}
	return map[string]any{"players": players}, nil
}

var (
	minecraftCounts = regexp.MustCompile(`There are (\d+)(?: of a max(?: of)? |/| out of maximum )(\d+) players online[.:]?`)
	// Names on Bedrock can have blanks and letters of every language.
	minecraftPlayer = regexp.MustCompile(`([\p{L}\p{N}_.*-]+(?: [\p{L}\p{N}_.*-]+)*)(?: \(([0-9a-fA-F-]{36})\))?`)
)

// parseMinecraftList reads the command list or "list uuids" of Minecraft servers. Older versions and some forks write
// the names on the next line; plugins put groups in front of them (default: Alice, Bob).
func parseMinecraftList(text string) (any, error) {
	at := minecraftCounts.FindStringSubmatchIndex(text)
	if at == nil {
		return nil, errNoAnswer
	}
	document := map[string]any{"online": number(text[at[2]:at[3]]), "max": number(text[at[4]:at[5]])}
	players := []any{}
	for _, line := range strings.Split(text[at[1]:], "\n") {
		// The prefix of the log: [12:00:00] [Server thread/INFO]: or [12:00:00 INFO]:
		if end := strings.LastIndex(line, "]: "); end >= 0 {
			line = line[end+3:]
		}
		if group, names, ok := strings.Cut(line, ": "); ok && !strings.Contains(group, ",") {
			line = names
		}
		for _, entry := range strings.Split(line, ",") {
			entry = strings.TrimSpace(entry)
			match := minecraftPlayer.FindStringSubmatch(entry)
			if match == nil || match[0] != entry || utf8.RuneCountInString(match[1]) > 32 {
				continue
			}
			player := map[string]any{"name": match[1]}
			if match[2] != "" {
				player["id"] = match[2]
			}
			players = append(players, player)
		}
	}
	document["players"] = players
	return document, nil
}
