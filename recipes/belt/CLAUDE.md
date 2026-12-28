# `belt` recipe

Builds and installs the `belt` CLI. Source lives in this repo, at the root
(see the root `CLAUDE.md`).

This recipe is consumed remotely: a machine's ralph config declares a
`[[recipe_sources]]` stanza pointing at this repo (source name `belt`), and
ralph merges the recipe with the identity `belt/belt`. The package
`working_dir` therefore names the source cache
(`~/.config/ralph/sources/belt`), not a dev checkout.

## What this recipe does

- `wave = 0`: builds `~/code/bin/belt` before the consuming repo's settings
  recipe (wave 1, for example thismoon's
  [`agent-config`](https://github.com/mad01/thismoon/tree/main/examples/dotfiles/recipes/agent-config))
  has agent-sync merge the settings template that registers the hooks
  pointing at it.
- Package only, the public layer per
  [thismoon ADR-0006](https://github.com/mad01/thismoon/blob/main/docs/adr/0006-recipe-layering-and-platform-deps.md).
  The guard-toggle config overlay (`~/.config/belt/config.yaml`, carries
  internal-name `exclude_paths`; a legacy `config.toml` beside it is read only
  when the YAML file is absent) and the hook registration are machine-private
  wiring and live in the consuming repo's companion recipe.
- The pi package `pi/` gets no item. pi loads it in place from
  `~/.config/ralph/sources/belt/pi`, so the sources cache ralph refreshes on
  every `ralph up` is the install, and the package calls the binary this
  recipe builds. The consuming repo declares the package in pi's
  `settings.json`, renders `~/.pi/agent/belt.json` when a machine needs more
  than the defaults, and checks that the package path exists.

The item key `packages.belt` is the one the thismoon recipe used, so the
package build state carries across the move. The recipe identity does change,
from `thismoon/belt` to `belt/belt`: an enable or hosts override keyed by the
old identity no longer matches.
