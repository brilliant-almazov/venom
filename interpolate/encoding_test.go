package interpolate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const readableXML = `<order id="7">
  <item sku="a&b">two</item>
</order>`

func TestEncodingHelpersRoundTrip(t *testing.T) {
	vars := map[string]string{"xml": readableXML}

	for name, input := range map[string]string{
		"base64":        "{{.xml | b64enc | b64dec}}",
		"gzip":          "{{.xml | gzip | gunzip}}",
		"gzip+base64":   "{{.xml | gzip | b64enc | b64dec | gunzip}}",
		"base64 inside": "{{.xml | b64enc | b64dec | gzip | gunzip}}",
	} {
		out, err := Do(input, vars)
		require.NoError(t, err, name)
		assert.Equal(t, readableXML, out, name)
	}
}

func TestGzipBase64IsDecodableText(t *testing.T) {
	encoded, err := Do("{{.xml | gzip | b64enc}}", map[string]string{"xml": readableXML})
	require.NoError(t, err)
	assert.NotContains(t, encoded, "<")

	decoded, err := Do("{{.body | b64dec | gunzip}}", map[string]string{"body": encoded})
	require.NoError(t, err)
	assert.Equal(t, readableXML, decoded)
}

func TestB64encKeepsStringInput(t *testing.T) {
	out, err := Do(`{{"venom" | b64enc}}`, nil)
	require.NoError(t, err)
	assert.Equal(t, "dmVub20=", out)
}

func TestToJSONOfAMapVarRoundTrips(t *testing.T) {
	vars := map[string]string{
		"payload":                     `{"a":1,"rows":[{"id":1}]}`,
		"payload.__Type__":            "Map",
		"payload.__Len__":             "2",
		"payload.a":                   "1",
		"payload.rows":                `[{"id":1}]`,
		"payload.rows.__Type__":       "Array",
		"payload.rows.rows0":          `{"id":1}`,
		"payload.rows.rows0.__Type__": "Map",
		"payload.rows.rows0.id":       "1",
	}

	out, err := Do("{{.payload | toJSON}}", vars)
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":1,"rows":[{"id":1}]}`, out)

	rows, err := Do("{{.payload.rows | toJSON}}", vars)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":1}]`, rows)

	called, err := Do("{{ toJson .payload }}", vars)
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":1,"rows":[{"id":1}]}`, called, "toJson called on a nested map var")

	list, err := Do("{{ toJson .payload.rows }}", vars)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"id":1}]`, list, "toJson called on a list var")
}
