package managedproxy

import (
	"strings"
	"testing"
)

// The import boundary is what keeps a remote configuration from naming a file
// on this computer, a network interface or an extra route. The core matches
// option keys case-insensitively and treats '_' as '-', so the boundary has to
// recognise every spelling, not just the canonical one.
func TestImportBoundaryRecognizesCoreKeyVariants(t *testing.T) {
	for _, fields := range []string{
		"interface_name: private-interface",
		"INTERFACE-NAME: private-interface",
		"Routing_Mark: 42",
		"CA: /private/ca.pem",
		"ca_path: /private/ca.pem",
		"Certificate: /private/client.pem",
		"PRIVATE_KEY: /private/key.pem",
		"xhttp-opts: {download-settings: {PRIVATE_KEY: /private/key.pem}}",
		"plugin-opts: {Certificate: /private/client.pem}",
		"future-option: [{TLS_OPTS: {CA: /private/ca.pem}}]",
		"xhttp-opts: {123: value, download-settings: {PRIVATE_KEY: /private/key.pem}}",
		"DIALER_PROXY: DIRECT",
		"dialer-proxy: DIRECT, DIALER_PROXY: private-target",
		"udp: false, UDP: true",
		"NAME: private-other-name",
	} {
		t.Run(fields, func(t *testing.T) {
			data := "proxies: [{name: example, type: http, server: example.com, port: 443, " + fields + "}]"
			if _, err := Parse([]byte(data), "test"); err == nil || strings.Contains(err.Error(), "private-") {
				t.Fatal("unsafe or ambiguous fields were accepted, or values leaked", err)
			}
		})
	}
	data := `proxies:
 - {NAME: entry, TYPE: http, SERVER: example.com, port: 8080, UDP: true}
 - {name: exit, type: http, server: example.com, port: 8081, DIALER_PROXY: entry, ws-opts: {PATH: /tunnel}}
`
	nodes, err := Parse([]byte(data), "test")
	if err != nil || len(nodes) != 2 {
		t.Fatal("valid key variants rejected", err)
	}
	if nodes[0].Config["udp"] != false || nodes[0].Config["UDP"] != nil || nodes[1].Config["dialer-proxy"] != nodes[0].ID || nodes[1].Config["DIALER_PROXY"] != nil {
		t.Fatal("key variants escaped MarchWarden's UDP policy or chain namespacing")
	}
}
