package resolve

import (
	"slices"
	"strings"

	"github.com/whaaaley/via/src/config"
)

type UnknownFlagError struct {
	Target string
	Arg    string
}

func (e *UnknownFlagError) Error() string {
	return "target " + e.Target + " has no flag " + e.Arg
}

type MissingValueError struct {
	Flag string
}

func (e *MissingValueError) Error() string {
	return "flag --" + e.Flag + " needs a value"
}

type UnexpectedValueError struct {
	Flag string
}

func (e *UnexpectedValueError) Error() string {
	return "flag --" + e.Flag + " takes no value"
}

func IsValue(mapping []string) bool {
	return slices.ContainsFunc(mapping, func(element string) bool { return strings.Contains(element, "{}") })
}

// Kept returns the target with the kept value's arguments after its own, or as it is when no value is kept.
func Kept(target config.Target, value string) config.Target {
	if target.Keep == nil || value == "" {
		return target
	}
	target.Argv = slices.Clone(target.Argv)
	for _, arg := range target.Keep.Args {
		target.Argv = append(target.Argv, strings.ReplaceAll(arg, "{}", value))
	}
	return target
}

func Argv(target config.Target, name string, args []string) ([]string, error) {
	argv := make([]string, len(target.Argv), len(target.Argv)+len(args))
	copy(argv, target.Argv)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(argv, args[i+1:]...), nil
		}
		flag, ok := strings.CutPrefix(arg, "--")
		if !ok {
			return nil, &UnknownFlagError{Target: name, Arg: arg}
		}
		flag, value, inline := strings.Cut(flag, "=")
		mapping, ok := target.Flags[flag]
		if !ok {
			return nil, &UnknownFlagError{Target: name, Arg: "--" + flag}
		}
		if !IsValue(mapping) {
			if inline {
				return nil, &UnexpectedValueError{Flag: flag}
			}
			argv = append(argv, mapping...)
			continue
		}
		if !inline {
			if i+1 == len(args) {
				return nil, &MissingValueError{Flag: flag}
			}
			i++
			value = args[i]
		}
		for _, element := range mapping {
			if element == "{}" {
				argv = append(argv, value)
			} else {
				argv = append(argv, strings.ReplaceAll(element, "{}", value))
			}
		}
	}
	return argv, nil
}
