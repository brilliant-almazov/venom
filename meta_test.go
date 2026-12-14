package venom

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func metaFixture() Meta {
	return mergeMeta(
		Meta{"priority": float64(2), "owner": map[interface{}]interface{}{"team": "core"}, "tags": []interface{}{"a"}},
		Meta{"tags": []interface{}{"smoke", "api"}, "flaky": false, "size": 1.5, "title": "login flow"},
	)
}

func TestMetaMergeTestcaseKeysOverride(t *testing.T) {
	m := metaFixture()

	assert.Equal(t, []interface{}{"smoke", "api"}, m["tags"])
	assert.Equal(t, map[string]interface{}{"team": "core"}, m["owner"])
	assert.Nil(t, mergeMeta(nil, Meta{}))
}

func TestMetaPairsFlattenNestedAndLists(t *testing.T) {
	assert.Equal(t, []MetaPair{
		{Name: "flaky", Value: "false"},
		{Name: "owner.team", Value: "core"},
		{Name: "priority", Value: "2"},
		{Name: "size", Value: "1.5"},
		{Name: "tags", Value: "smoke"},
		{Name: "tags", Value: "api"},
		{Name: "title", Value: "login flow"},
	}, metaFixture().Pairs())
}

func TestMetaFilterMatches(t *testing.T) {
	cases := map[string]bool{
		"priority=2":        true,
		"priority=2.0":      true,
		"priority!=2":       false,
		"priority>=2":       true,
		"priority>2":        false,
		"priority<3":        true,
		"priority<=1":       false,
		"size>1":            true,
		"owner.team=core":   true,
		"owner.team!=core":  false,
		"owner.team~co":     true,
		"tags=api":          true,
		"tags=web":          false,
		"tags!=web":         true,
		"tags!=api":         false,
		"tags~mok":          true,
		"flaky=false":       true,
		"title~login":       true,
		"title>1":           false,
		"missing=x":         false,
		"missing!=x":        true,
		"owner=core":        false,
		"priority=two":      false,
		"title=login flow":  true,
		"title=login=flow":  false,
		"owner.team>=1":     false,
		"tags>=0":           false,
		"owner.team= core ": false,
	}

	for text, want := range cases {
		f, err := parseMetaFilter(text)
		require.NoError(t, err, text)
		assert.Equal(t, want, f.matches(metaFixture()), text)
	}
}

func TestMetaFilterIsCaseSensitive(t *testing.T) {
	for text, want := range map[string]bool{
		"owner.team=core":  true,
		"owner.team=Core":  false,
		"Owner.team=core":  false,
		"title~Login":      false,
		"tags=SMOKE":       false,
		"flaky=False":      false,
		"title=login flow": true,
	} {
		f, err := parseMetaFilter(text)
		require.NoError(t, err, text)
		assert.Equal(t, want, f.matches(metaFixture()), text)
	}
}

func TestMetaFilterIssueExample(t *testing.T) {
	m := mergeMeta(
		Meta{"boundary": "entry", "owner-team": "alpha", "anything": []interface{}{"a", "b", "c"}},
		Meta{"feature": "items", "crit": float64(8), "nested": map[interface{}]interface{}{"region": "eu", "tier": float64(2)}},
	)

	filters, err := parseMetaFilters([]string{"feature=items", "crit>=8", "nested.region=eu", "owner-team=alpha", "anything=b"})
	require.NoError(t, err)

	_, mismatch := firstMismatch(m, filters)
	assert.False(t, mismatch)

	filters, err = parseMetaFilters([]string{"feature=items", "crit>8"})
	require.NoError(t, err)

	_, mismatch = firstMismatch(m, filters)
	assert.True(t, mismatch)
}

func TestMetaFilterRejectsMissingKeyOrOperator(t *testing.T) {
	for _, text := range []string{"priority", "=2", ""} {
		_, err := parseMetaFilter(text)
		assert.ErrorIs(t, err, ErrBadMetaFilter, text)
	}
}

func TestMetaFiltersCombineWithAnd(t *testing.T) {
	filters, err := parseMetaFilters([]string{"tags=smoke", "priority>=2"})
	require.NoError(t, err)

	_, mismatch := firstMismatch(metaFixture(), filters)
	assert.False(t, mismatch)

	filters, err = parseMetaFilters([]string{"tags=smoke", "priority>=3"})
	require.NoError(t, err)

	f, mismatch := firstMismatch(metaFixture(), filters)
	assert.True(t, mismatch)
	assert.Equal(t, "priority>=3", f.text)
}
