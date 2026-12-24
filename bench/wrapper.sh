#!/bin/sh
# examples/search.toml written by hand as a shell wrapper, with the targets scripts/compared tries.
fail() { echo "wrapper: $1" >&2; exit 2; }
target=${1:?usage: wrapper <name> [flags...] [-- <arg>...]}
shift

# Each argument is taken off the front, and what it becomes is put on the end, so nothing is split or quoted again.
left=$#
while [ "$left" -gt 0 ]; do
  arg=$1; shift; left=$((left - 1))
  if [ "$arg" = -- ]; then
    while [ "$left" -gt 0 ]; do set -- "$@" "$1"; shift; left=$((left - 1)); done
    break
  fi
  flag=${arg%%=*}
  case $target$flag in
    rg--context | grep--context | rg--include | grep--include | show--out)
      if [ "$flag" != "$arg" ]; then value=${arg#*=}
      elif [ "$left" -gt 0 ]; then value=$1; shift; left=$((left - 1))
      else fail "$flag needs a value"; fi ;;
    rg--ignore-case | grep--ignore-case | rg--files | grep--files | show--quiet)
      [ "$flag" = "$arg" ] || fail "$flag takes no value" ;;
    *) fail "$target has no flag $flag" ;;
  esac
  case $target$flag in
    rg--ignore-case | grep--ignore-case) set -- "$@" --ignore-case ;;
    rg--files | grep--files) set -- "$@" --files-with-matches ;;
    rg--context) set -- "$@" --context "$value" ;;
    grep--context) set -- "$@" "--context=$value" ;;
    rg--include) set -- "$@" --glob "$value" ;;
    grep--include) set -- "$@" "--include=$value" ;;
    show--out) set -- "$@" --output "$value" ;;
    show--quiet) set -- "$@" --silent ;;
  esac
done

case $target in
  rg) exec rg --line-number --no-heading "$@" ;;
  grep) exec grep --recursive --line-number --extended-regexp --binary-files=without-match "$@" ;;
  show) exec printf '%s\n' "$@" ;;
  seven) exit 7 ;;
  filtered) sh -c 'echo hi; exit 7' | cat ;;
  *) fail "no target $target" ;;
esac
