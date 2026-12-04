package core

import "strings"

// splitPath splits a path or pattern into segments. A single leading slash and
// any trailing slashes are dropped, so "/users/42/" and "users/42" are
// equivalent. The root path ("" or "/") yields no segments.
func splitPath(p string) []string {
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimRight(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// isParam reports whether a pattern segment is a ":name" parameter.
func isParam(seg string) bool {
	return len(seg) > 1 && seg[0] == ':'
}

// matchPath matches path against pattern segment by segment. Segment counts
// must be equal; literal segments must match exactly (case-sensitive); ":name"
// matches exactly one non-empty segment and its value is stored in params.
// There is no "*" wildcard. A trailing slash is normalized away. On mismatch it
// returns (nil, false); on a match with no params, params is an empty map.
func matchPath(pattern, path string) (params map[string]string, ok bool) {
	ps := splitPath(pattern)
	xs := splitPath(path)
	if len(ps) != len(xs) {
		return nil, false
	}
	params = make(map[string]string)
	for i, seg := range ps {
		if isParam(seg) {
			if xs[i] == "" {
				return nil, false
			}
			params[seg[1:]] = xs[i]
			continue
		}
		if seg != xs[i] {
			return nil, false
		}
	}
	return params, true
}

// specificity returns the number of literal (non-":param") segments in
// pattern. A higher value is more specific and wins the tie-break.
func specificity(pattern string) int {
	n := 0
	for _, seg := range splitPath(pattern) {
		if !isParam(seg) {
			n++
		}
	}
	return n
}
