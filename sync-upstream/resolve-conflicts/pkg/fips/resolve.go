package fips

import (
	"fmt"
	"strings"

	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/conflict"
	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/gitutil"
)

const Marker = "RHTAS FIPS - DO NOT REMOVE"

func IsFIPSConflict(block conflict.Block) bool {
	return strings.Contains(block.Ours, Marker) || strings.Contains(block.Theirs, Marker)
}

func ResolveAll() (resolved, partiallyResolved, failed []string, err error) {
	files, err := gitutil.ConflictingFiles()
	if err != nil {
		return nil, nil, nil, err
	}
	for _, f := range files {
		hasFIPS, fullyResolved, resolveErr := Resolve(f)
		if !hasFIPS {
			continue
		}
		if resolveErr != nil {
			fmt.Printf("  SKIP %s (fips: %v)\n", f, resolveErr)
			failed = append(failed, f)
			continue
		}
		if fullyResolved {
			if err := gitutil.Add(f); err != nil {
				fmt.Printf("  WARN %s: %v\n", f, err)
				failed = append(failed, f)
				continue
			}
			fmt.Printf("  OK   %s (fips)\n", f)
			resolved = append(resolved, f)
		} else {
			fmt.Printf("  PARTIAL %s (fips: non-FIPS conflicts remain)\n", f)
			partiallyResolved = append(partiallyResolved, f)
		}
	}
	return
}

// Resolve processes a single file. It returns whether the file contained FIPS
// conflicts and whether all conflicts were resolved.
func Resolve(path string) (hasFIPS, fullyResolved bool, err error) {
	result, err := conflict.ResolveFile(path, func(block conflict.Block) (string, bool) {
		return block.Theirs, IsFIPSConflict(block)
	})
	return result.Resolved > 0, result.Resolved > 0 && result.Remaining == 0 && err == nil, err
}
