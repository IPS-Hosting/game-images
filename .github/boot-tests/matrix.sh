#!/usr/bin/env bash
# Turns the build plan of `cartridge catalog plan` (stdin) into the boot test matrix: one entry per game, the default
# variant when it is in the plan, else the first planned variant. Skipped games (config.json) are left out.
# Output: [{"short", "variant", "knownPhase", "knownFailure"}], variant "" for the default variant; knownPhase is the
# phase in which the game is known to fail (config.json), "" if it is not a known failure.
set -euo pipefail
config="$(dirname "$0")/config.json"
jq -c --slurpfile config "$config" '
  group_by(.short)
  | map(
      (map(select(.tags | index("latest"))) + .)[0] as $b
      | {
          short: $b.short,
          # The tag after the CalVer tag is the variant tag ("latest" for the default variant).
          variant: (if ($b.tags | index("latest")) then "" else $b.tags[1] end),
          knownPhase: ($config[0].knownFailures[$b.short].phase // ""),
          knownFailure: ($config[0].knownFailures[$b.short].reason // "")
        }
    )
  | map(select($config[0].skip[.short] == null))'
