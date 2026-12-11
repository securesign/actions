package conflict

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

var ErrPartial = errors.New("some conflicts were resolved; conflicts remain")

type Result struct {
	Resolved  int
	Remaining int
}

func (r Result) UnresolvedError(pattern string) error {
	if r.Resolved == 0 {
		return fmt.Errorf("no resolvable %s conflicts", pattern)
	}
	if r.Remaining > 0 {
		return ErrPartial
	}
	return nil
}

// ResolveFile writes recognized blocks and copies all other bytes unchanged.
func ResolveFile(path string, resolve func(Block) (string, bool)) (Result, error) {
	file, err := os.Open(path)
	if err != nil {
		return Result{}, fmt.Errorf("opening file: %w", err)
	}
	parsed, err := Parse(file)
	file.Close()
	if err != nil {
		return Result{}, fmt.Errorf("parsing conflicts: %w", err)
	}

	var result Result
	var output strings.Builder
	for _, section := range parsed.Sections {
		if section.Conflict == nil {
			output.WriteString(section.raw)
			continue
		}
		replacement, ok := resolve(*section.Conflict)
		if !ok {
			result.Remaining++
			output.WriteString(section.raw)
			continue
		}
		result.Resolved++
		if replacement != "" {
			if section.ending == "\r\n" {
				replacement = strings.ReplaceAll(replacement, "\n", section.ending)
			}
			output.WriteString(replacement)
			output.WriteString(section.ending)
		}
	}
	if result.Resolved > 0 {
		if err := os.WriteFile(path, []byte(output.String()), 0644); err != nil {
			return result, fmt.Errorf("writing file: %w", err)
		}
	}
	return result, nil
}

func ResolveLines(block Block, choose func(ours, theirs string) (string, bool)) (string, bool) {
	ours := strings.Split(block.Ours, "\n")
	theirs := strings.Split(block.Theirs, "\n")
	if len(ours) != len(theirs) {
		return "", false
	}
	matched := false
	for i, line := range ours {
		if line == theirs[i] && strings.TrimSpace(line) == "" {
			continue
		}
		chosen, ok := choose(line, theirs[i])
		if !ok {
			return "", false
		}
		ours[i], matched = chosen, true
	}
	return strings.Join(ours, "\n"), matched
}
