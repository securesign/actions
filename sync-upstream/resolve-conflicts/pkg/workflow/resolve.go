package workflow

import (
	"regexp"
	"strings"

	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/conflict"
	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/gitutil"
	"github.com/securesign/actions/sync-upstream/resolve-conflicts/pkg/semver"
)

var usesRe = regexp.MustCompile(`^([ \t]*(?:-[ \t]*)?uses:[ \t]+)([^@\s]+)@[^\s#]+[ \t]+#[ \t]*v([0-9]+\.[0-9]+(?:\.[0-9]+)?)(?:[ \t].*)?$`)

var ErrPartial = conflict.ErrPartial

func IsMatch(path string) bool {
	return strings.HasPrefix(path, ".github/workflows/") &&
		(strings.HasSuffix(path, ".yml") || strings.HasSuffix(path, ".yaml"))
}

func ResolveAll() (resolved, failed []string, err error) {
	return gitutil.ResolveConflicts("workflow", IsMatch, Resolve)
}

func IsActionBump(block conflict.Block) bool {
	_, ok := resolveActionBump(block)
	return ok
}

func ResolveActionBump(block conflict.Block) string {
	if resolved, ok := resolveActionBump(block); ok {
		return resolved
	}
	return block.Ours
}

func resolveActionBump(block conflict.Block) (string, bool) {
	return conflict.ResolveLines(block, func(ours, theirs string) (string, bool) {
		a := usesRe.FindStringSubmatch(ours)
		b := usesRe.FindStringSubmatch(theirs)
		if a == nil || b == nil || a[1] != b[1] || a[2] != b[2] {
			return "", false
		}
		switch comparison := semver.Compare(a[3], b[3]); {
		case comparison < 0:
			return theirs, true
		case comparison > 0:
			return ours, true
		default:
			return "", false
		}
	})
}

func Resolve(inputPath string) error {
	result, err := conflict.ResolveFileWithStrictMarkers(inputPath, resolveActionBump)
	if err != nil {
		return err
	}
	return result.UnresolvedError("action bump")
}
