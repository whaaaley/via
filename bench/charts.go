package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// dated writes into the charts named which version of each tool was measured, when and on what. Stave fills in the numbers.
func dated(text []byte, charts []string, date, computer string, rows []*row) ([]byte, error) {
	var file struct {
		Version int              `json:"version"`
		Charts  []map[string]any `json:"charts"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		return nil, err
	}
	found := 0
	for _, chart := range file.Charts {
		name, _ := chart["file"].(string)
		if !slices.Contains(charts, name) {
			continue
		}
		found++
		chart["date"], chart["computer"] = date, computer
		bars, _ := chart["rows"].([]any)
		if err := versions(bars, rows); err != nil {
			return nil, fmt.Errorf("charts.json, %s: %w", name, err)
		}
	}
	if found != len(charts) {
		return nil, fmt.Errorf("charts.json has %d of the charts %s", found, strings.Join(charts, ", "))
	}
	return json.Marshal(file)
}

func versions(bars []any, rows []*row) error {
	for _, r := range rows {
		at := slices.IndexFunc(bars, func(bar any) bool {
			fields, _ := bar.(map[string]any)
			return fields["name"] == r.Tool
		})
		if at < 0 {
			return fmt.Errorf("no row is named %s", r.Tool)
		}
		bars[at].(map[string]any)["version"] = r.Version
	}
	return nil
}

// peakLines writes one run's peak as GNU time's own -v would, with the tool's name for its command.
func peakLines(tool string, kib []float64) string {
	var lines strings.Builder
	for _, peak := range kib {
		fmt.Fprintf(&lines, "Command being timed: %q\nMaximum resident set size (kbytes): %.0f\n", tool, peak)
	}
	return lines.String()
}

// processor gives the short name of the one in /proc/cpuinfo, such as Core i7-8700K. Only Linux has the file, so elsewhere it stays unknown, to be written by hand.
func processor(cpuinfo []byte, err error) (string, error) {
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	for line := range strings.Lines(string(cpuinfo)) {
		key, name, _ := strings.Cut(line, ":")
		if strings.TrimSpace(key) != "model name" {
			continue
		}
		name, _, _ = strings.Cut(strings.NewReplacer("Intel(R) ", "", "(R)", "", "(TM)", "").Replace(name), " CPU")
		return strings.TrimSpace(name), nil
	}
	return "unknown processor", nil
}
