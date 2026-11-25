package domain

import (
	"fmt"
	"strconv"
	"strings"
)

type balancePathSegment struct {
	key      string
	index    int
	hasIndex bool
}

// ValidBalancePath reports whether path is a supported JSON lookup up to eight
// segments, for example data.items[0].balance.
func ValidBalancePath(path string) bool {
	_, err := parseBalancePath(path)
	return err == nil
}

// LookupBalancePath resolves a path against decoded JSON without external
// dependencies.
func LookupBalancePath(root any, path string) (any, bool) {
	segments, err := parseBalancePath(path)
	if err != nil {
		return nil, false
	}
	current := root
	for _, segment := range segments {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment.key]
		if !ok {
			return nil, false
		}
		if segment.hasIndex {
			items, ok := current.([]any)
			if !ok || segment.index >= len(items) {
				return nil, false
			}
			current = items[segment.index]
		}
	}
	return current, true
}

func parseBalancePath(path string) ([]balancePathSegment, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("json path is empty")
	}
	parts := strings.Split(path, ".")
	if len(parts) > 8 {
		return nil, fmt.Errorf("json path is deeper than 8 segments")
	}
	segments := make([]balancePathSegment, 0, len(parts))
	for _, part := range parts {
		segment := balancePathSegment{index: -1}
		if open := strings.IndexByte(part, '['); open >= 0 {
			segment.key = part[:open]
			rest := part[open:]
			if !strings.HasSuffix(rest, "]") || strings.Count(rest, "[") != 1 || strings.Count(rest, "]") != 1 {
				return nil, fmt.Errorf("json path %q has an invalid index", path)
			}
			raw := rest[1 : len(rest)-1]
			index, err := strconv.Atoi(raw)
			if err != nil || index < 0 {
				return nil, fmt.Errorf("json path %q has an invalid index", path)
			}
			segment.index = index
			segment.hasIndex = true
		} else {
			segment.key = part
		}
		if strings.TrimSpace(segment.key) == "" {
			return nil, fmt.Errorf("json path %q has an empty key", path)
		}
		if strings.ContainsAny(segment.key, "[]") {
			return nil, fmt.Errorf("json path %q has an invalid key", path)
		}
		segments = append(segments, segment)
	}
	return segments, nil
}
