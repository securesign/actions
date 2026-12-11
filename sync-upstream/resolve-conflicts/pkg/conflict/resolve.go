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
	return resolveFile(path, resolve, false)
}

func ResolveFileWithStrictMarkers(path string, resolve func(Block) (string, bool)) (Result, error) {
	return resolveFile(path, resolve, true)
}

func resolveFile(path string, resolve func(Block) (string, bool), rejectStrayClosingMarker bool) (Result, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Result{}, fmt.Errorf("checking file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Result{}, fmt.Errorf("not a regular file: %s", path)
	}

	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return Result{}, fmt.Errorf("opening file: %w", err)
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return Result{}, fmt.Errorf("checking open file: %w", err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return Result{}, fmt.Errorf("file changed while opening: %s", path)
	}
	parsed, err := Parse(file)
	if err != nil {
		return Result{}, fmt.Errorf("parsing conflicts: %w", err)
	}

	if rejectStrayClosingMarker && parsed.strayClosingMarker {
		return Result{}, errors.New("unexpected closing conflict marker")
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
		if _, err := file.WriteAt([]byte(output.String()), 0); err != nil {
			return result, fmt.Errorf("writing file: %w", err)
		}
		if err := file.Truncate(int64(output.Len())); err != nil {
			return result, fmt.Errorf("truncating file: %w", err)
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
		if line == theirs[i] {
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
