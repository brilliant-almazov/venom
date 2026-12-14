package venom

import (
	"errors"
	"fmt"
	"strings"
)

// ErrBadMetaFilter is returned when a --meta expression has no key or no operator.
var ErrBadMetaFilter = errors.New("bad --meta expression")

// metaOperators are the operators of a --meta expression, two-character ones first so ">=" is not read as ">".
var metaOperators = []string{">=", "<=", "!=", ">", "<", "~", "="}

// metaFilter is one --meta expression: a dotted key, an operator and the value to compare with.
type metaFilter struct {
	text  string
	key   string
	op    string
	value string
}

// parseMetaFilter reads "key<op>value"; the key ends at the first operator character.
func parseMetaFilter(text string) (metaFilter, error) {
	at := strings.IndexAny(text, "<>!=~")
	if at <= 0 {
		return metaFilter{}, fmt.Errorf("--meta %q: %w: want key=value, key!=value, key>=N, key<=N, key>N, key<N or key~text", text, ErrBadMetaFilter)
	}

	rest := text[at:]

	for _, op := range metaOperators {
		if strings.HasPrefix(rest, op) {
			return metaFilter{text: text, key: strings.TrimSpace(text[:at]), op: op, value: rest[len(op):]}, nil
		}
	}

	return metaFilter{}, fmt.Errorf("--meta %q: %w: unknown operator", text, ErrBadMetaFilter)
}

// parseMetaFilters reads every --meta expression; the first bad one is the error.
func parseMetaFilters(texts []string) ([]metaFilter, error) {
	filters := make([]metaFilter, 0, len(texts))

	for _, text := range texts {
		f, err := parseMetaFilter(text)
		if err != nil {
			return nil, err
		}

		filters = append(filters, f)
	}

	return filters, nil
}

// firstMismatch returns the first filter the meta does not match; ok is false when every filter matches.
func firstMismatch(meta Meta, filters []metaFilter) (metaFilter, bool) {
	for _, f := range filters {
		if !f.matches(meta) {
			return f, true
		}
	}

	return metaFilter{}, false
}
