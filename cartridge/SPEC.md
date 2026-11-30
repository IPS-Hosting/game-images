# Cartridge v1: Game Definition Specification

Normative specification of the IPS Hosting game definition (`games/<short>/game.yaml`, `apiVersion: 1`).

- Schema: [`schema/game-definition.v1.json`](schema/game-definition.v1.json) (JSON Schema 2020-12, strict).
- Generated tables: [`schema/engine-features.v1.json`](schema/engine-features.v1.json) (§1.1),
  [`schema/categories.v1.json`](schema/categories.v1.json) (§7.2). Written by `go generate`; a test fails when they are stale.
- Reference implementation: this Go module (`github.com/ips-hosting/game-images/cartridge`), used by the catalog CI,
  the game daemon and the runner (`cartridge`). The platform API re-implements only conditions (§5.3), value validation (§7.2),
  the engine table (§1.1) and flag derivation (§8) and must follow this document exactly.
- CLI (`cmd/cartridge`): per game (a game directory, its `game.yaml` or `games/...`) `check`, `render [-set key=value]
  [-install]`, `build` (game image with docker or podman, prints the run command) and `test` (builds the image and
  boot-tests it: start with installation, ready, query, graceful stop, restart, ready, stop), `import egg` (draft from a
  Pterodactyl/Pelican egg); for the repository
  `catalog check`, `catalog generate` (READMEs, §10), `catalog images [-check]` (pinned image references),
  `catalog plan` and `catalog build` (build matrix and builds, §10), `schema`; in containers `run`, `init`, `hooks`
  and `snapshot-env` (§4, §10). Engines use the Go packages.

## 1. Purpose and principles

A definition is the complete, product-independent description of one game. Adding a game means adding one
file to this repository: no daemon, API or frontend release.

- **Data, not code.** Game-specific logic that cannot be declared runs as a `script` stage (§3.2) or a hook
  (§5.5) in a container, never as code in the daemon.
- **One engine.** The daemon renders a *start plan* (§4) and hands it to `cartridge init` (the runner of this module, `cmd/cartridge`), a small static binary
  mounted read-only into every game container. It applies the file operations inside the container and
  execs the game.
- **Templates only for values.** Go templates (§5.1) appear only in value fields: `run.exec`, every `env`,
  steamcmd `branch`, config `values`/`template`, hook paths, `replace.replacement` and `writeFile.content`.
  Everything that decides *whether* something happens is a structured condition (§5.3). Images, URLs,
  install paths and extra args are literals.
- **No commercial data.** Prices derive from the platform resource plan and `requirements`.

### 1.1 Versioning

`apiVersion: 1` is the only format version. Engines parse **strictly**: unknown fields are an error
(`cartridge.Parse`). The minimum engine version of a definition is computed, not declared:

- `engine-features.v1.json` is `{"baseline": n, "features": [{"path": "/run/tmpfs", "engine": n}, ...]}`.
- `path` is a JSON pointer pattern over the source document; `*` matches exactly one segment (array
  index or map key); segments use RFC 6901 escaping (`~1` = `/`, `~0` = `~`).
- A feature applies when the document contains a non-null value whose pointer has the same number of
  segments and matches segment by segment. Presence counts, also `false`.
- `MinEngine(d) = max(baseline, engine of every applying feature)` (`cartridge.MinEngine`). It is defined on
  the source document only; for a `Definition` built in code (not from `Parse`) it returns `EngineVersion`.
- Adding a field within apiVersion 1 adds a table entry with the next engine version. The platform stores
  the result per revision and serves a revision only to daemons with `EngineVersion >= engine`.
- Why both: `apiVersion` changes only with breaking changes, and `Parse` rejects other versions. Additive
  fields stay within apiVersion 1, but strict parsing makes an older daemon reject a revision that uses
  them; the engine version lets the platform keep serving such a daemon the last revision it can run
  (for example during a canary rollout of ipsd). Definitions never declare it: it is computed.
- Everything of the first release of apiVersion 1 is engine 1 (`EngineBaseline`), so the table is empty.
  `cartridge.EngineVersion` is the version this module implements; a daemon reports the version it
  implements completely.

## 2. Identity and catalog

| Field | Notes |
|---|---|
| `apiVersion` | `1` |
| `short` | `^[a-z0-9]{1,32}$`, unique, equal to the directory name. The universal key. |
| `name`, `description` | Localized text (§2.1). Without `description` the platform fills it from Steam. |
| `steamAppId` | Store app id of the game (not the dedicated server). |
| `image` | https URL of a cover (absolute, no credentials, at most 2048 characters). Overrides `cover.webp` of the game directory (§2.3); without both, the platform image is kept. |
| `tags` | 0–6 unique values from the vocabulary (`cartridge.Tags`, schema `$defs.tag`). |
| `sources` | Provenance list (§2.2). |

### 2.1 Localized text

`{ de, en }`: every text is German and English. The platform panel shows German, the generated READMEs and the
Docker Hub descriptions show English. A plain string is a text that is the same in both languages (game names,
terms such as `PvP`). Texts must not be blank.

### 2.2 Sources

Each entry: `kind` (`manual`, `egg`, `amp`, `lgsm`), `ref` (upstream file and commit), `license` (SPDX id),
`converter` (`name@version`), `importedSha256` (sha256 of the unedited converter output, base of 3-way
re-imports). Non-manual sources require `ref` and `license`. Upstream license texts are kept in the
repository's `THIRD_PARTY_NOTICES.md`, one section per upstream repository.

### 2.3 Cover

`games/<short>/cover.webp` is the picture of the game in the catalog of the platform: WebP, at most 300 KiB, every side
300 to 2048 pixels (`catalog.CheckCover`). The platform crops it (cards 4:5, order page 4:3), so the subject belongs
in the middle. The cover is not part of the game image and does not change its fingerprint. Use artwork that the
publisher provides for this purpose (store or press kit); it stays the property of its owner. Every cover needs a row in
`games/COVERS.md` (short, game, rights holder, source; `catalog.CheckCoverCredit`); covers are not covered by the
license of the repository.

## 3. Run and install

### 3.1 `run`

| Field | Notes |
|---|---|
| `image` | Literal image reference. Exactly one of `image` and `imageVariants`. |
| `imageVariants` | `{setting, images: {value: image}}`. `setting` is a STRINGENUM with declared `values` (no `valuesSource`); the map keys equal its values exactly. |
| `dataPath` | Mount point of the data volume, default `/home/ips-hosting` (egg-based definitions: `/home/container`). Clean, absolute, below `/home/` or `/srv/`, or `/data` or `/server` (or below them): the data directory is customer-writable and must never shadow system directories. |
| `workingDir` | Literal, relative to `dataPath` (default `dataPath`). |
| `env` | Name → template. `TZ`, `HOME` and `IPS_*` are reserved; loader variables (`LD_*`, `DYLD_*`) must be literals (also in script stages). |
| `machineId` | `true`: the engine creates a stable random id once in the server's private directory and binds it read-only to `/etc/machine-id`. Definitions cannot bind-mount anything else. |
| `tmpfs` | Up to 8 unique, clean absolute paths that get a fresh tmpfs per start (the root filesystem is read-only; Wine/Xvfb need e.g. `/tmp`). Only `/tmp`, `/var/tmp`, `/run` or below them. Mounted `exec,nosuid,nodev` (games load native libraries from `/tmp`), at most 512 MiB each, counted against the memory limit. Without a tmpfs, `/tmp` is a private, persistent directory of the server. |
| `exec` / `shell` | Start command (§4). |
| `console`, `stop`, `ready` | §6. |

**Images.** Images come from the own repositories (`OwnImagePrefixes`: `ipshosting/*`, `ghcr.io/ips-hosting/*`,
including mirrors) or from `AllowedImagePrefixes` (pelican/parkervcp yolks, itzg, docker library). Every image, own
images included, is pinned by tag and digest (`name:tag@sha256:…`), so a new image build reaches game servers only
through a new definition revision and its canary rollout. Own images use CalVer build tags (`YYYY.MM.DD[.N]`);
Renovate keeps tags and digests current. The container
runs unprivileged with hardened defaults (read-only root, dropped capabilities, no-new-privileges).

**Paths.** All definition paths are relative to the data directory. The runner (`cartridge`) resolves them inside the
container, confined to the data directory with `os.Root`, so neither `..` nor symlinks can escape.

**Engine environment** of every game and install container: `TZ`, `HOME` (= `dataPath`; steamcmd stages
§3.2), `IPS_DATA_PATH`, `IPS_SERVER_ID`, `IPS_SERVER_IP`, `IPS_RAM_MB`, `IPS_CPU_THREADS`, and
`IPS_PORT_<ID>` / `IPS_PORT_<ID>_EXPOSED` per port.

### 3.2 `install`: ordered stages

Each stage runs as its own short-lived container (default image `DefaultInstallerImage`, `ipshosting/installer`; the stage command
replaces the image entrypoint, so any image can host a stage) with the data
directory mounted at `dataPath`, unprivileged and with network access. Each stage has an optional `when`
condition (§5.3). Install, update and validate run the same stages; validate adds `validate` to steamcmd.
An empty `install` means that the image installs itself. `hooks.postInstall` runs after the stages.

| Kind | Fields | Semantics |
|---|---|---|
| `steamcmd` | `appId`, `login` (`anonymous`/`host`), `platform`, `branch` (template) or `beta`, `steamSdk`, `dir` (literal), `extraArgs` (literals); no `env` | Runs `steamcmd +runscript <file>`; the engine writes the runscript (`SteamcmdStage.Runscript`). Credentials and branch passwords never appear in argv or the environment. A rendered branch must match `^[A-Za-z0-9._-]{1,64}$`. |
| `download` | `url` (literal https), `checksum` (required, `sha256:<hex>`; always present in the plan, engines refuse a stage with an empty checksum), `dest`, `extract.format` (`none`, `zip`, `tar`, `tar.gz`, `tar.xz`), `extract.stripComponents` | Verified download. |
| `script` | `shell`, `env`, `image` (literal) | POSIX `sh` script. The installer image provides `steamcmd`, `curl`, `jq`, `unzip`, `tar`, `$STEAMCMD_DIR`. `shell` is not a template: values come in via `env`. |

steamcmd options:
- `beta: {branchSetting, passwordSetting?}`: the branch is the trimmed value of `branchSetting` (STRING or
  STRINGENUM) unless it is empty or `public` (case-insensitive); the password (HIDDENSTRING) is used only
  with a branch. Mutually exclusive with `branch`.
- `steamSdk: true`: after the install, the runner (`cartridge`) links `<dir>/linux64/steamclient.so` to
  `.steam/sdk64/steamclient.so` and `<dir>/steamclient.so` (Steam app directories keep the 32-bit library
  at the top level) to `.steam/sdk32/steamclient.so`. The install plan carries these as generated
  `ensureDir` + `symlink` post-install operations, before the definition's own `hooks.postInstall`.
- The installer image's `steamcmd` retries exit code 8 ("Missing configuration", frequent with a fresh
  `HOME`) up to two times; a stage fails only when the last run fails.
- `HOME` of a steamcmd stage is `/ips/steam-home`: a private per-stage directory outside the data directory
  (Steam config and token cache), deleted after the stage.

**Host login isolation.** A definition with a `login: host` steamcmd stage or Steam Workshop mods with `login: host` (§7.4) must not
have `script` or `download` stages, so files chosen by the definition or the customer never run next to the host's
Steam credentials. The engine mounts the data directory of install stages at a fixed path, not at `dataPath`.

## 4. Start

`run.exec` (argv, no shell) and `run.shell` (`sh -c`) are mutually exclusive. If both are missing, the image
entrypoint runs.

- **`exec`** items:
  - A **plain item** is a template that always produces exactly one argv item, also when it renders empty.
  - The **object form** `{arg, value?, when?}` is dropped when `when` is false or `arg` renders empty. With
    `value`, the pair is dropped when the value renders empty, otherwise both items are appended.
- **`shell`** is **not** a template. Setting values reach it through `run.env`
  (`NAME: '{{ .Setting "name" }}'`, then `"$NAME"`), so settings can never inject shell syntax.

The **start plan** (`cartridge.Render`) is the fully rendered result: image, command, environment, `machineId`,
`tmpfs`, config files, pre-start hooks, console, stop, ready, players, query and evaluated preconditions.
The **install plan** (`cartridge.RenderInstall`) holds the stages and post-install operations. Nothing in a
plan is a template.

## 5. Templates, conditions, config files, hooks

### 5.1 Template engine

Go `text/template` with a restricted context and function whitelist.

- **Context:** `.Setting "key"` (current value, then default, then `""`), `.SettingBool`, `.SettingInt`,
  `.SettingList`; `(.Port "id").Container` / `.Exposed` / `.Protocol`; `.Server.ID`, `.Server.IPv4`,
  `.Server.CpuThreads`, `.Server.RamMB`, `.Server.DiskGB`; `.Timezone`.
- **Functions:** `and or not len eq ne lt le gt ge` · `default bool boolInt ternary int intf` ·
  `add sub mul div max min` · `lower upper trim quote replace printf contains hasPrefix hasSuffix` ·
  `bcrypt` (bcrypt hash with cost 10 and a new salt per render, for password files of plugins; empty
  values and values over 72 bytes are errors).

Variables and `if`/`range`/`with` are allowed; `range` only over `.SettingList "key"`, not nested, and without `bcrypt` in its body (the customer sizes the list). Inside `with`/`range` dot is the pipeline value and the
context is reachable through `$`. `define`, `block` and `template`, other functions, fields outside the
context and undeclared settings or ports are validation errors.

### 5.2 Output rules

- `Render`/`RenderInstall` reject undeclared settings and run `ValidateValue` (§7.2) on every supplied value.
- Rendered values must not contain NUL bytes and are used verbatim (paths and branches are trimmed).
- Limits: one rendered field at most 64 KiB (`MaxRenderedField`, enforced while rendering), all rendered text of a
  plan at most 1 MiB (`MaxRenderedPlan`); a setting value at most 64 KiB (`MaxSettingValue`), a STRINGLIST at most
  1000 items.
- Config values must not contain line breaks (no injected keys).
- Rendered paths must be relative and must not escape the data directory.

### 5.3 Conditions

Used by `visibleWhen`, `preconditions[].check` and every `when` (stages, exec items, config files, hooks).
A condition is an object with **exactly one operator**:

| Form | True when |
|---|---|
| `{setting: k, equals: "v"}` / `{setting: k, notEquals: "v"}` | value `==` / `!=` v (exact, case-sensitive) |
| `{setting: k, in: ["a", "b"]}` | value is one of the list (1–64 items) |
| `{setting: k, truthy: true\|false}` | truthiness of the value equals the operand |
| `{setting: k, minLength: n}` / `{setting: k, maxLength: n}` | length in Unicode code points `>= n` / `<= n` |
| `{setting: k, matches: "re"}` | RE2 regex (at most 512 characters) matches anywhere in the value (anchor with `^…$`); an invalid pattern is false |
| `{setting: k, notContains: other}` | the value of `other` does not contain the value of `k`, with the ASCII letters `A`–`Z` compared case-insensitively (no Unicode case folding); an empty value of `k` is always true |
| `{all: [c, …]}` / `{any: [c, …]}` / `{not: c}` | conjunction / disjunction of 1–16 conditions / negation; no `setting` |

- The value of a setting is its current value, else its default, else `""`. Comparisons are on the string form.
- **Truthiness:** the value with ASCII whitespace (space, `\t`, `\n`, `\v`, `\f`, `\r`) trimmed from both ends is
  false when empty, `0` or `false` in any ASCII letter case, otherwise true. No Unicode trimming or case folding.
  BOOLEAN settings hold `'0'`/`'1'`.
- **Regular expressions** (`matches` here, `validation.pattern` in §7.2) use RE2 syntax and semantics on code points
  (Go `regexp`). Implementations in other languages must use an RE2 engine or the subset that behaves the same
  (e.g. JavaScript `RegExp` with the `u` flag rejects some RE2 syntax and accepts backreferences, which RE2 does not).
- Referenced settings must be declared. Nesting is at most 8 levels: the condition itself is level 1, every `all`,
  `any` or `not` adds one.
- Implementations: `cartridge.EvalCondition(cond, settings)` in Go; the platform evaluates the same JSON shape.

### 5.4 `config`: managed config files

Applied by the runner (`cartridge`) inside the container before every start (`configfile.Apply`), written atomically.
`path` and `createFrom` are literals.

| Format | Keys | Semantics |
|---|---|---|
| `properties` | `key` | `key=value` (also reads `key: value`); values are escaped for `java.util.Properties` (`\` → `\\`, leading whitespace), so the game reads exactly the rendered value |
| `kv` | `key` | `key<delimiter>value`, `delimiter` (kv only) default `=` |
| `ini` | `Section.key` (split at the last dot), `key` = global | missing sections are appended; section headers may carry a trailing `;`/`#` comment |
| `json` | dot path, `\.` for a literal dot (`a.b\.c`) | value type from the plan's type hint (below); later duplicates of a managed key are removed |
| `yaml` | as json | comments and order preserved, types as for json; documents whose managed path crosses an anchor, alias or merge key are refused; strings that YAML 1.1 reads as bool/null (`yes`, `on`, `~`, …) are quoted |
| `lines` | line prefix | every line starting with the prefix is replaced by the value (the full line); the longest matching prefix wins; missing lines are appended. The rendered line must start with its prefix and must not start with a longer managed prefix. |
| `xml` | element path from the root, `.`-separated: `A.B.C` (text) or `A.B@attr` (attribute); any step may carry one predicate `name[attr=value]`, e.g. `ServerSettings.property[name=ServerName]@value` | sets the text or attribute of the first element matching every step (a predicate step matches only elements whose attribute has exactly that value); missing elements (and the root of an empty file) are created, with the predicate attribute set. Predicate values may contain `.` and `@` but not `]`; an element with child elements cannot be set. Comments, processing instructions, whitespace (also before `/>`) and CRLF line endings are preserved, self-closing tags are kept. A UTF-8 BOM is kept, whitespace between it and an XML declaration is removed. Values must be valid UTF-8 and XML 1.0 characters. |
| `template` | – | full file render, overwrites (escape hatch) |

For key/value formats every occurrence of a managed key gets the value, later duplicates are removed,
unmanaged content is preserved and missing keys are appended. Applying the same values twice yields the same
file. Options: `onlyIfExists` (skip files the game creates on first start), `createFrom` (copy a template
file first, only when the file is missing), `when`.

**JSON/YAML types.** `PlanConfigFile.types` maps a key to `string`, `number` or `bool`, derived from the
value template: a literal by its own syntax (`8`, `false`, else string); a single `.Setting` of a NUMBER or
NUMBERENUM setting, `.SettingInt`, a port or a numeric `.Server` fact is a number; `.SettingBool` is a bool;
a single `.Setting` of a STRING, HIDDENSTRING, STRINGENUM or STRINGLIST setting and `.Server.IPv4` are
**always strings**, also when the existing value is a number. Without a hint (BOOLEAN via `.Setting`,
expressions, mixed text) the type of the existing value is kept; a new value is a string. A rendered value
without the syntax of its type (e.g. an empty number) is written as a string.

**Order before every start:** the runner (`cartridge`) applies the `preStart` hooks first, then the config files (both in
list order), so hooks can create directories and default files that config then manages. Missing parent directories of
config files are created.

### 5.5 `hooks`

`postInstall` runs after the install stages, `preStart` before every start, both inside the container. Each
operation has an optional `when` and exactly one of: `copyIfMissing {from, to}`, `symlink {target, link}`,
`replace {path, pattern (RE2), replacement}`, `ensureDir {path}`, `writeFile {path, content, mode, ifMissing}`.
`replacement` is literal (no `$1` expansion). `writeFile.ifMissing: true` writes only when the file does not exist.

## 6. Console, stop, ready, players, query

- **`run.console.via`**: `stdin` (default), `rcon` (`port`, `passwordSetting`: HIDDENSTRING) or `none`.
- **`run.stop`**: `via: signal` (default, `signal` default `SIGTERM`) or `via: command` (`command` over the
  console channel); `timeoutSeconds` (1–600, default 10), then the server is killed.
- **`run.ready.pattern`**: RE2 regex on console lines; marks starting → running and drives the boot test.
- **`players.joinPattern` / `leavePattern`**: player counting from console lines.
- **`query.protocol`** (every protocol except `none` needs `port`; fields of other protocols are errors):
  - `a2s`; `minecraft` (optional `fallbackPort`)
  - `rcon`: `passwordSetting`, `command` + `pattern` (named groups `name`, `map`, `players`, `maxPlayers`,
    `version`) or `countLinesCommand` + `countLinesSkip`
  - `http`: `path` (literal, starts with `/`), `scheme` (`http` default, `https`), `insecure` (https only),
    JSON dot `paths` (`name`, `map`, `version`, `players`, `maxPlayers`, `playerList`; `playerName` and
    `playerId` are relative to an entry of `playerList` and need it). The engine builds
    `scheme://<server IPv4>:<exposed port><path>`; the host is never configurable. `user` + `passwordSetting`
    (both or neither, https only) send HTTP basic auth. A count path that resolves to an array
    counts its entries; without `players`, the length of `playerList` is the player count; a `playerList` of
    plain strings is a list of names (`query.ParseHTTP`).
  - `none` (default)
- **Query result** (`query.Result`): `name`, `map`, `version`, `players`, `maxPlayers` and
  `playerList` (`[{name, id}]`, `id` = UUID, Steam ID or another stable id). Engines fill what the protocol
  provides (a2s: name, map, version, player names; minecraft: name, version, the player sample; rcon: the
  named groups; http: the paths) and apply `Clamp` (at most 256 players, strings trimmed to 128 bytes).

## 7. Ports, settings, files, preconditions

### 7.1 Ports

`identifier` (`^[a-z][a-z0-9_]{0,31}$`, unique), `protocol` (`TCP`/`UDP`), `default` (1024–65535: privileged ports belong to host services), `group`, `static`.
Ports of one group keep their spacing during allocation. `default`+`protocol` must be unique, and the
generated environment names must be unique (`game` and `game_exposed` cannot both exist).

### 7.2 Settings

- `key`: `^[a-zA-Z][a-zA-Z0-9_.-]{0,127}$`, unique **case-insensitively**.
- `type`: `STRING`, `HIDDENSTRING` (the only way to pass secrets), `MULTILINESTRING`, `NUMBER`, `BOOLEAN`
  (`'0'`/`'1'`), `STRINGENUM`, `NUMBERENUM`, `STRINGLIST` (JSON array of strings).
- `default` (string), `values` (`{value, label}`, enums only) or `valuesSource` (platform value source),
  `visibleWhen` (condition), `userEditable`.
- `category`: an id of `categories.v1.json` (`general` default, `network`, `gameplay`, `world`, `admin`,
  `mods`, `steamBeta`, `advanced`, `performance`); the file holds the de/en labels. Order within a
  category is the list order.
- `generate: {length (4–256), charset: alnum (default) | hex}`: STRING/HIDDENSTRING only, without default (or
  `''`); the platform fills a random value at server creation when the value is empty.
- `validation: {required?, min?, max?, integer?, minLength?, maxLength?, pattern?}`, checked by
  `cartridge.ValidateValue(setting, value)`:
  0. Every value is at most 65536 bytes in UTF-8 (`MaxSettingValue`; bytes, not UTF-16 code units), valid UTF-8
     without NUL; only MULTILINESTRING may contain `\r`/`\n`.
  1. Empty value: invalid if `required`, otherwise valid (no further rules).
  2. Type: BOOLEAN `'0'`/`'1'`; NUMBER/NUMBERENUM match `^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$` and are a
     finite IEEE 754 double (`1e999` is invalid); STRINGLIST a JSON array of at most 1000 strings
     (`MaxSettingListItems`); enums with `values` one of them.
  3. `integer` (no fraction, no exponent), `min`, `max` on the number (NUMBER and NUMBERENUM only); `minLength`,
     `maxLength` (code points) and `pattern` (RE2 as in §5.3, must match the **whole** value) on the string types
     STRING, HIDDENSTRING, MULTILINESTRING and STRINGENUM only. Rules on other types are validation errors.
  Non-empty defaults must pass `ValidateValue`. MULTILINESTRING settings may not be referenced in config
  `values` (only in `template` files, env and args).

### 7.3 Files and preconditions

- **`protectedFiles`**: `[{path (glob, relative to the data directory, leading / allowed), readOnly?: true,
  hidden?}]`, at least one flag true. Panel file-manager guard rails, not a security boundary. Earlier
  entries take precedence (platform: hidden → no read/write, readOnly → no write, priority = list index).
- **`backupIgnore`**: globs excluded from backups.
- **`preconditions`**: `check` (condition), `message`, `severity` (`error` blocks the start, `warning` is
  shown in the panel). `StartPlan.Blocking()` returns the failed errors.

### 7.4 Mods

`mods: [{provider, settings, dir, <provider>: {…}}]` (at most 4, unique `dir`, every setting in one entry): the engine
installs the mods listed in the STRINGLIST `settings` (1–4) into `dir` (relative to `dataPath`) before the `preStart`
hooks of every start. Every provider has its own options object, named like the provider, so a new provider is a new
enum value and a new object: existing definitions stay valid.

| `provider` | Options | Entries |
|---|---|---|
| `curseforge` | `curseforge: {gameId}`; mods of another game are refused | `<modId>` (the newest file) or `<modId>:<fileId>` (pinned) |
| `steamworkshop` | `steamworkshop: {appId, login}`; `login` is `anonymous` (default) or `host` (§3.2); needs a steamcmd install stage; one entry per `appId` | `<itemId>` exactly (no spaces or leading zeros); other entries are folders of the user and are ignored |

At most 256 mods per entry; the first entry of a mod wins (`StartPlan.Mods`, `cartridge.ParseModRef`). A curseforge
entry that is no mod reference and every mod beyond the limit are skipped: `StartPlan.Mods[].skipped` lists them with
the reason, engines log them as warnings, and the server starts with the other mods.

**CurseForge**

- **Resolution** (`cartridge/mods.CurseForge.Resolve`): the newest available release, else beta, else any
  file; required dependencies are added recursively (once per mod; a listed mod wins over the same mod as a
  dependency); at most 512 files. Files without a download URL (the author forbids third-party downloads) or
  without SHA-1 make the mod unusable.
- **Installation** (`cartridge/mods.Install`): verified downloads (SHA-1, https from `edge.forgecdn.net` or
  `mediafilez.forgecdn.net`, size limit) into `<dataPath>/.cartridge/mods/<provider>/<modId>/<fileId>/<file>`,
  relative symlinks `<dir>/<file>`. Managed links of mods that are no longer listed are removed and the stash is
  pruned; other files in `dir` (the user's own mods) are never touched, and a listed file whose name is taken
  by such a file is skipped. Links into the former ipsd stash `.ips-hosting/curseforge/mods` count as managed.
- **Errors**: an unusable mod (not found, another game, no download, no checksum) and a file that cannot be
  installed are skipped with a warning, and the installed files of that mod stay (`Install`, `retain`); when CurseForge cannot be reached or rejects the key, all
  installed mods stay as they are; the same holds for listed mods without an API key (a warning, the server
  starts).
- **Keys**: the platform uses its own CurseForge key; game images need the user's key in
  `CURSEFORGE_API_KEY` (https://console.curseforge.com), which never reaches the game process.

**Steam Workshop**

The provider is for games whose server cannot download Workshop items itself (Arma 3). Most games can
(`+host_workshop_collection` of Garry's Mod, `-automanagedmods` of ARK): their definitions pass the ids to the game
and have no `mods` entry, which costs no steamcmd run before the start.

- **Download**: `StartPlan.Mods[].stage` is a steamcmd stage (§3.2, absent when no item is listed) whose runscript
  downloads every item (`workshop_download_item <appId> <itemId>`) into
  `<dataPath>/.cartridge/mods/steamworkshop/steamapps/workshop/content/<appId>/<itemId>`. A failed item does not stop
  the others. The engine runs the stage again for the missing items that have a partial download
  (`mods.RetryWorkshopItems`: steamcmd times out on big items and continues where it stopped), at most 5 runs in total
  (`WorkshopAttempts`). An item without a partial download was refused and is not tried again in this start.
- **Links** (`cartridge/mods.LinkWorkshop`, run by the runner inside the container): relative symlinks
  `<dir>/<itemId>`. Managed links and downloads of items that are no longer listed are removed; other entries of
  `dir` are never touched, and an item whose name is taken by such an entry is skipped. Links into the former
  production layout `Steam/steamapps/workshop/content` count as managed.
- **Errors**: an item that cannot be downloaded is skipped with a warning (its older download stays linked); the
  server starts.
- **Login**: `login: host` uses the Steam account of the platform, standalone `STEAM_USERNAME` and `STEAM_PASSWORD`;
  the credentials never reach the game process.

### 7.5 Config schemas

`games/<short>/config-schemas/<file>.schema.yaml` (at most 16) describes the known keys of one config file, so that
the panel can show a form next to its text editor. The name says which file it is: `<file>` is the file name of
`path` (`server.properties.schema.yaml`), with a prefix when two files of the game have the same name
(`caves-server.ini.schema.yaml`). A config schema is documentation: engines ignore it, it is not part of the game
image and does not change its fingerprint. Format: `schema/config-schema.v1.json`, `cartridge.ParseConfigSchema`.

| Field | Meaning |
|---|---|
| `apiVersion` | `1` |
| `path` | The file: a clean literal path relative to `dataPath`, one schema per path. |
| `format` | How the editor reads and writes the file, see below. A file that the definition manages (`config`, §5.4) has the format of its config entry; a `cfg` schema also fits a `lines` entry and a `kv` entry with a blank as delimiter. |
| `delimiter` | `kv` only: separates key and value, default `=`. |
| `booleans` | `{ 'true': 'True', 'false': 'False' }` (quote the keys): how the file writes booleans when it is not `true`/`false`. Not for `json` and `yaml`. |
| `name`, `description` | Localized text (§2.1). |
| `categories` | 1–32 groups `{name, description, fields}`; at most 256 fields with unique keys. |

| Format | File | Keys | Booleans |
|---|---|---|---|
| `properties` | Java `.properties`, `key=value` | `key` | `true`/`false` |
| `cfg` | Source engine config, `key "value"` | `key` | `1`/`0` |
| `kv` | `key<delimiter>value` lines | `key` | `true`/`false` |
| `ini` | INI file with sections | `Section.key` (split at the last dot), `key` = before the first section | `true`/`false` |
| `json`, `yaml` | JSON or YAML document | dot path, `\.` for a literal dot, array elements by index (`listeners.0.motd`) | JSON/YAML booleans |
| `xml` | XML document | element path as in §5.4: `A.B`, `A.B@attr`, `A.b[attr=value]@attr` | `true`/`false` |

Keys are addressed exactly as in `config[].values` (§5.4), so a key of a schema and a managed key of the same file
are the same key. Keys of `properties`, `cfg` and `kv` match `[A-Za-z0-9_.-]{1,128}`; keys of `properties`,
`cfg`, `kv` and `ini` are unique without regard to case. In `json` and `yaml` a NUMBER is written as a number, a
BOOLEAN as a boolean and every other type as a string.

A field is `{key, name, description, type, default, values, validation, managedBy}` with the meaning of a setting (§7.2):
`type` is `STRING`, `HIDDENSTRING`, `NUMBER`, `BOOLEAN` or `STRINGENUM` (with `values`); `validation` takes `min`,
`max`, `integer` (NUMBER) and `minLength`, `maxLength`, `pattern` (strings); `default` is the value the game uses
when the key is missing, as written in the file.

The editor changes only the values that were changed and keeps everything else of the file. **Managed keys** are
read-only in the panel, because a start overwrites them: keys that the definition manages in the same file
(`config[].values`, §5.4; every key of a `template` file), and fields with `managedBy: <setting key>`, for keys that
the game or its image writes from a setting without a config entry (e.g. from the environment).

## 8. Flags, requirements

- **Flags** are derived (`cartridge.EffectiveFlags`); `flags` only overrides `showMap`, `showPlayerCount`,
  `steamConnect`, `consoleCommands`:

  | Flag | Derived value |
  |---|---|
  | `installable` | `install` is non-empty (not overridable) |
  | `showMap` | query `a2s`, or `rcon` with a `pattern` that has a named group `map`, or `http` with `paths.map` |
  | `showPlayerCount` | query protocol is not `none`, or a `players` pattern is set |
  | `steamConnect` | `steamAppId` is set and query is `a2s` |
  | `consoleCommands` | `run.console.via` is not `none` (an override `true` requires a console channel) |

- **`requirements`**: `minCpuThreads`, `minRam` (MB), `minDiskspace` (GB). Ordering, downgrades and game
  switches are gated by them.

## 9. Validation

1. **JSON Schema** (CI and platform API, package `cartridge/schema`, `schema.ValidateSchema`): structure,
   types, enums, unknown fields.
2. **Parse** (`cartridge.Parse`, every consumer): strict decoding (unknown fields rejected, JSON types as in the
   schema: no `1` for a string, `yes` for a bool or `null` for an object) plus the schema's size and range limits
   (`TestSchemaAndParseAgreeOnMutations` keeps both in sync), plus structural and
   semantic checks without the schema library: required fields and enums, references to settings and ports,
   setting types of references, defaults and validation rules, conditions, images and digests, literal
   fields without templates, path escapes, tmpfs rules, reserved environment variables, host-login
   isolation, query protocol fields, template whitelist.
3. **Default render:** start and install plans must render with all settings at their defaults.

## 10. Game images

Every catalog game has one image `ipshosting/<short>` with two modes: **standalone** (`cartridge run`, the entrypoint: a
single `docker run` without the platform) and **platform** (`cartridge init <plan>`: an engine such as ipsd renders the
plan and mounts the runner). The images are generated from the definitions;
`games/<short>/README.md` (also the Docker Hub description) is generated by `cartridge catalog generate` and checked by CI.

- **`build`** (engines ignore it, catalog definitions must have it): `base` (a pinned image, §3.1) or `context`
  (`.` for a `Dockerfile` next to the definition, or a subdirectory of the game directory, with a Dockerfile that builds the base). Definitions with
  `run.imageVariants` declare `build.variants`: one entry per variant with `base`/`context` and `tag`; each
  variant is its own image tag (`ipshosting/minecraft:java21`), the default variant also gets `latest`.
  With `build`, a script stage `image` must be the game image: in standalone mode the image runs the stages itself.
- **Image contents** (`cartridge/image/Dockerfile`): the base, the runner (`/usr/local/bin/cartridge`), the
  definition (`/cartridge/game.yaml`), curl, jq, unzip, tar and xz for script stages, steamcmd of the installer
  image (`/opt/cartridge`) for games with steamcmd stages, the JSON argv of the base image (`/cartridge/base-command.json` and the
  label `com.ips-hosting.cartridge.base-command`; engines use it for definitions without `run.exec` and
  `run.shell`) and the environment of the image at build time (`/cartridge/image-env.json`). Entrypoint:
  `cartridge run`.
- **`cartridge run`** (standalone mode):
  1. As root, it creates the data directory and the `run.tmpfs` targets, hands them to `PUID`:`PGID` (default
     1000; the data directory only when its owner differs) and drops the privileges.
  2. Settings come from environment variables: the key in UPPER_SNAKE_CASE (`serverName` → `SERVER_NAME`,
     `cartridge.EnvName`); names of the runtime, the shell and the image (`HOSTNAME`, `PATH`, `JAVA_HOME`,
     `IPS_*`, …) get the prefix `CARTRIDGE_SETTING_`. A variable that still has its value from the image
     (`image-env.json`) is not a setting. Two settings must not map to the same name (validation). The image
     variant is fixed (`CARTRIDGE_VARIANT`). Empty `generate` settings get a random value once, stored in
     `<dataPath>/.cartridge/generated-settings.json`. Missing `required` settings stop the start with the
     variable names. Ports keep their `default` unless `CARTRIDGE_PORT_<ID>` is set (container port = exposed
     port). `.Server`: RAM and CPU from the cgroup limits, disk from the volume, IPv4 from `CARTRIDGE_PUBLIC_IP`
     (default empty).
  3. The install stages run inside the container on the first start, after a change of the install plan, with
     `CARTRIDGE_UPDATE=true` (default for definitions with steamcmd stages: every start updates the game) and with
     `CARTRIDGE_VALIDATE=true`. steamcmd uses `<dataPath>/.cartridge/steam` as HOME; `login: host` takes
     `STEAM_USERNAME` and `STEAM_PASSWORD`, which never reach a script stage or the game process.
  4. It renders the start plan, fails on error preconditions, installs the mods (§7.4, `CURSEFORGE_API_KEY`),
     applies config files and `preStart` hooks (§5.4, §5.5) and runs the game as PID 1 (§4). The first SIGTERM or SIGINT (`docker stop`, Ctrl+C) becomes the stop of
     the definition (§6): `stop.command` on the stdin of the game (the container console is copied into the same
     pipe), else `stop.signal`. `run.machineId` is not supported standalone.
- **Builds** (`.github/workflows/images.yml`, `internal/build`; docker or podman): `cartridge catalog plan`
  computes a fingerprint per image over the definition (with references to the image itself blanked), the base
  or build context (a context that is the game directory without the definition, the README, the cover and the config schemas), the runner and build sources and the Dockerfile, and plans only images whose fingerprint tag
  (`fp-<16 hex>`, `<tag>-fp-<16 hex>`) is not published; the fingerprint is also the label
  `com.ips-hosting.cartridge.fingerprint`. Every build gets a new CalVer tag (`YYYY.MM.DD[.N]`,
  `<tag>-YYYY.MM.DD[.N]`), the moving tag and, last, the fingerprint tag. A Renovate update of a base image thus
  rebuilds exactly the affected games; the Renovate update of a reference to the image itself rebuilds nothing.

## 11. Repository and CI

- `games/<short>/game.yaml`: one directory per game.
- The `cartridge` workflow runs `go test` (including the catalog test and the generated-file check),
  `cartridge catalog check` and `cartridge catalog images -check` on changes to `games/**` and
  `cartridge/**`. The `images` workflow builds the game images after merges (§10).
- PR CI checks schema, semantics, default render and the existence of pinned images (registry v2 API, a
  missing own tag is a warning), all without pulling. Boot tests (install → start → ready → query → stop)
  run on platform game hosts as part of the platform lifecycle (`testing` → `published`) and on image or
  build changes, not in GitHub Actions.
