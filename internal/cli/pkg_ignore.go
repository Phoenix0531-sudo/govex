package cli

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type goxIgnoreRule struct {
	pattern string
	negate  bool
	dirOnly bool
	rooted  bool
}

var protectedPkgFiles = map[string]bool{
	"_mod.gox":   true,
	"_mod.lock":  true,
	"go.mod":     true,
	"go.sum":     true,
	".goxignore": true,
}

// pruneGoxIgnored removes files and directories matched by .goxignore inside pkgDir.
// Missing .goxignore is a no-op. Package metadata files are never removed.
func pruneGoxIgnored(pkgDir string) error {
	data, err := os.ReadFile(filepath.Join(pkgDir, ".goxignore"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	rules := parseGoxIgnore(string(data))
	if len(rules) == 0 {
		return nil
	}

	type candidate struct {
		abs   string
		rel   string
		isDir bool
	}
	var all []candidate
	walkErr := filepath.WalkDir(pkgDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == pkgDir {
			return nil
		}
		rel, err := filepath.Rel(pkgDir, p)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() && protectedPkgFiles[slash] {
			return nil
		}
		all = append(all, candidate{abs: p, rel: slash, isDir: d.IsDir()})
		return nil
	})
	if walkErr != nil {
		return walkErr
	}

	// Determine final ignore state per entry (last matching rule wins, respecting negation).
	ignored := make(map[string]bool, len(all))
	var toRemove []candidate
	for _, c := range all {
		ign := matchGoxIgnoreRules(rules, c.rel, c.isDir)
		// If a parent directory was ignored, inherit ignore unless explicitly negated.
		if !ign && isUnderIgnoredDir(c.rel, ignored) && !isExplicitlyNegated(rules, c.rel, c.isDir) {
			ign = true
		}
		ignored[c.rel] = ign
		if ign {
			toRemove = append(toRemove, c)
		}
	}

	// If a directory contains a kept (negated) child, do not remove the directory itself.
	keepDir := make(map[string]bool)
	for _, c := range all {
		if !c.isDir && !ignored[c.rel] || (!c.isDir && protectedPkgFiles[c.rel]) {
			dir := path.Dir(c.rel)
			for dir != "." && dir != "/" {
				keepDir[dir] = true
				dir = path.Dir(dir)
			}
		}
	}
	for _, c := range all {
		if !c.isDir && protectedPkgFiles[c.rel] {
			dir := path.Dir(c.rel)
			for dir != "." && dir != "/" {
				keepDir[dir] = true
				dir = path.Dir(dir)
			}
		}
	}

	// Remove deepest entries first.
	sort.Slice(toRemove, func(i, j int) bool {
		return len(toRemove[i].rel) > len(toRemove[j].rel)
	})
	for _, c := range toRemove {
		if c.isDir && keepDir[c.rel] {
			continue
		}
		if err := os.RemoveAll(c.abs); err != nil {
			return err
		}
	}
	return nil
}

func parseGoxIgnore(content string) []goxIgnoreRule {
	var rules []goxIgnoreRule
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r := goxIgnoreRule{}
		if strings.HasPrefix(line, "!") {
			r.negate = true
			line = strings.TrimSpace(line[1:])
			if line == "" {
				continue
			}
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		if strings.HasPrefix(line, "/") {
			r.rooted = true
			line = strings.TrimPrefix(line, "/")
		}
		if line == "" {
			continue
		}
		r.pattern = filepath.ToSlash(line)
		rules = append(rules, r)
	}
	return rules
}

func matchGoxIgnoreRules(rules []goxIgnoreRule, rel string, isDir bool) bool {
	matched := false
	for _, r := range rules {
		if matchSingleRule(r, rel, isDir) {
			matched = !r.negate
		}
	}
	return matched
}

func isExplicitlyNegated(rules []goxIgnoreRule, rel string, isDir bool) bool {
	neg := false
	for _, r := range rules {
		if matchSingleRule(r, rel, isDir) {
			neg = r.negate
		}
	}
	return neg
}

func isUnderIgnoredDir(rel string, ignored map[string]bool) bool {
	dir := path.Dir(rel)
	for dir != "." && dir != "/" {
		if ignored[dir] {
			return true
		}
		dir = path.Dir(dir)
	}
	return false
}

func matchSingleRule(r goxIgnoreRule, rel string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	if ok, err := path.Match(r.pattern, rel); err == nil && ok {
		return true
	}
	if r.rooted || strings.Contains(r.pattern, "/") {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if ok, err := path.Match(r.pattern, seg); err == nil && ok {
			return true
		}
	}
	return false
}
