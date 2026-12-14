package venom

import (
	"fmt"
	"strings"
)

// metaProperties is the xunit <properties> block of a meta map; nil when the map is empty.
func metaProperties(m Meta) *PropertiesXML {
	pairs := m.Pairs()
	if len(pairs) == 0 {
		return nil
	}

	props := &PropertiesXML{Properties: make([]PropertyXML, 0, len(pairs))}

	for _, p := range pairs {
		props.Properties = append(props.Properties, PropertyXML{Name: p.Name, Value: p.Value})
	}

	return props
}

// protocolMeta is the "## Metadata" section of a protocol, one "- name: value" line per leaf; empty when the map is.
func protocolMeta(m Meta) string {
	pairs := m.Pairs()
	if len(pairs) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString(protocolHeadMeta + "\n\n")

	for _, p := range pairs {
		fmt.Fprintf(&b, "- %s: %s\n", p.Name, p.Value)
	}

	b.WriteString("\n")

	return b.String()
}
