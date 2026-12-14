package venom

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const metaSuite = `name: meta suite
meta:
  area: billing
  owner:
    team: core
testcases:
- name: smoke case
  meta:
    tags: [smoke, api]
    priority: 1
    owner:
      team: edge
  steps:
  - type: recorder
    value: smoke
- name: slow case
  meta:
    tags: [slow]
    priority: 3
  steps:
  - type: recorder
    value: slow
`

const plainSuite = `name: plain suite
testcases:
- name: plain case
  meta:
    anything: goes
  unknown_key: kept running
  steps:
  - type: recorder
    value: plain
`

func metaRun(t *testing.T, format string, filters ...string) (string, []string) {
	dir := t.TempDir()
	suite := filepath.Join(dir, "meta.yml")
	plain := filepath.Join(dir, "plain.yml")
	require.NoError(t, os.WriteFile(suite, []byte(metaSuite), 0o644))
	require.NoError(t, os.WriteFile(plain, []byte(plainSuite), 0o644))
	testLoggerOnce.Do(func() { InitTestLogger(t) })

	var seen []string

	v := New()
	v.RegisterExecutorBuiltin("recorder", recordExecutor{mu: &sync.Mutex{}, seen: &seen})
	v.OutputDir = dir
	v.OutputFormat = format
	v.ProtocolDir = filepath.Join(dir, "protocols")
	v.MetaFilters = filters
	ctx := context.Background()
	require.NoError(t, v.Parse(ctx, []string{suite, plain}))
	require.NoError(t, v.Process(ctx, []string{suite, plain}))
	require.NoError(t, v.OutputResult())
	assert.Equal(t, StatusPass, v.Tests.Status)

	return dir, seen
}

func metaRead(t *testing.T, path ...string) string {
	b, err := os.ReadFile(filepath.Join(path...))
	require.NoError(t, err)

	return string(b)
}

func TestMetaRunSelectsReportsAndWritesProtocol(t *testing.T) {
	dir, seen := metaRun(t, "xml", "tags=smoke", "owner.team=edge")
	assert.Equal(t, []string{"smoke"}, seen, "non-matching testcases are skipped, not run")

	xml := metaRead(t, dir, "test_results_meta.xml")
	assert.Contains(t, xml, `<property name="area" value="billing"></property>`)
	assert.Contains(t, xml, `<property name="owner.team" value="edge"></property>`)
	assert.Contains(t, xml, `<property name="tags" value="smoke"></property>`)
	assert.Contains(t, xml, `<property name="tags" value="api"></property>`)
	assert.Contains(t, xml, "meta: does not match --meta tags=smoke")

	found, err := filepath.Glob(filepath.Join(dir, "protocols", "*", "smoke-case*.md"))
	require.NoError(t, err)
	require.Len(t, found, 1)

	protocol := metaRead(t, found[0])
	assert.Contains(t, protocol, "## Metadata\n\n- area: billing\n- owner.team: edge\n- priority: 1\n- tags: smoke\n- tags: api\n")
}

func TestMetaRunMalformedExpressionStopsTheRun(t *testing.T) {
	dir := t.TempDir()
	suite := filepath.Join(dir, "meta.yml")
	require.NoError(t, os.WriteFile(suite, []byte(metaSuite), 0o644))
	testLoggerOnce.Do(func() { InitTestLogger(t) })

	var seen []string

	v := New()
	v.RegisterExecutorBuiltin("recorder", recordExecutor{mu: &sync.Mutex{}, seen: &seen})
	v.OutputDir = dir
	v.MetaFilters = []string{"tags=smoke", "priority"}

	err := v.Parse(context.Background(), []string{suite})
	require.ErrorIs(t, err, ErrBadMetaFilter)
	assert.Empty(t, seen, "a malformed --meta expression runs nothing")
}

func TestMetaRunJSONCarriesTheMergedMap(t *testing.T) {
	dir, seen := metaRun(t, "json")
	assert.Equal(t, []string{"smoke", "slow", "plain"}, seen, "no --meta runs everything, unknown keys included")

	out := metaRead(t, dir, "test_results_meta.json")
	assert.Contains(t, out, `"area": "billing"`)
	assert.Contains(t, out, `"team": "edge"`)
	assert.Contains(t, out, `"priority": 3`)
}
