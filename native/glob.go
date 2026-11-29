package main

import (
	"path"
	"strings"
)

// nameMatches is the filter's matching rule, the same as the browser build's. The filter holds one or more terms
// separated by ";" (a name matching any term is kept). A term without wildcards matches anywhere in the name, as
// before. A term with * (any run of characters), ? (one character) or [abc] / [a-z] / [!a] (one of a set) is
// a pattern for the whole name, like a file manager's: "*.mp3", "IMG_20??.jpg", "report*". Case never matters.
func nameMatches(name, filter string) bool {
	name = strings.ToLower(name)
	any := false
	for _, t := range strings.Split(strings.ToLower(filter), ";") {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		any = true
		if strings.ContainsAny(t, "*?[") {
			p := strings.ReplaceAll(strings.ReplaceAll(t, "[!", "[^"), `\`, "/") // "\" is not an escape here
			if ok, err := path.Match(p, strings.ReplaceAll(name, `\`, "/")); err == nil {
				if ok {
					return true
				}
				continue
			}
		}
		if strings.Contains(name, t) { // a plain term, or a pattern that is not valid (an unclosed "[")
			return true
		}
	}
	return !any
}
