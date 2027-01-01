#!/bin/sh
# examples/search.toml written by hand as a shell wrapper, with the targets scripts/compared tries.
set -eu
fail() { echo "wrapper: $1" >&2; exit 2; }
# Whether the first word is one of the rest.
among() {
  one=$1
  shift
  for other; do [ "$one" != "$other" ] || return 0; done
  return 1
}
target=${1:?usage: wrapper <name> [flags...] [-- <arg>...]}
shift
switches='' values=''
if among "$target" rg grep; then switches='--ignore-case --files' values='--context --include'; fi
if [ "$target" = show ]; then switches=--quiet values=--out; fi

# Each argument is taken off the front, and what it becomes is put on the end, so nothing is split or quoted again.
left=$#
while [ "$left" -gt 0 ]; do
  arg=$1; shift; left=$((left - 1))
  if [ "$arg" = -- ]; then
    while [ "$left" -gt 0 ]; do set -- "$@" "$1"; shift; left=$((left - 1)); done
    break
  fi
  flag=${arg%%=*} value=''
  if among "$flag" $values; then
    if [ "$flag" != "$arg" ]; then value=${arg#*=}
    elif [ "$left" -gt 0 ]; then value=$1; shift; left=$((left - 1))
    else fail "$flag needs a value"; fi
  elif among "$flag" $switches; then [ "$flag" = "$arg" ] || fail "$flag takes no value"
  else fail "$target has no flag $flag"; fi

  if [ "$flag" = --ignore-case ]; then set -- "$@" --ignore-case
  elif [ "$flag" = --files ]; then set -- "$@" --files-with-matches
  elif [ "$flag" = --quiet ]; then set -- "$@" --silent
  elif [ "$flag" = --out ]; then set -- "$@" --output "$value"
  elif [ "$target" = grep ]; then set -- "$@" "$flag=$value"
  elif [ "$flag" = --include ]; then set -- "$@" --glob "$value"
  else set -- "$@" "$flag" "$value"; fi
done

if [ "$target" = rg ]; then exec rg --line-number --no-heading "$@"; fi
if [ "$target" = grep ]; then exec grep --recursive --line-number --extended-regexp --binary-files=without-match "$@"; fi
if [ "$target" = show ]; then exec printf '%s\n' "$@"; fi
if [ "$target" = seven ]; then exit 7; fi
[ "$target" = filtered ] || fail "no target $target"
sh -c 'echo hi; exit 7' | cat
