// Tests for the tools that read the networks on each switch port and turn
// a VLAN interface of a switch on or off.
package tools_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RonaldPhilipsen/omada-mcp/internal/fakectrl"
	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
	"github.com/RonaldPhilipsen/omada-mcp/internal/tools"
)

func switchVlanTools(b *tools.Base) []mcpkit.Tool {
	return []mcpkit.Tool{b.SwitchPortNetworksList(), b.SwitchNetworkEnable()}
}

// TestSwitchPortNetworksListRoundTrip pins omada_switch_port_networks_list:
// GET .../networks-detail with the paging, and the rows come back unchanged.
func TestSwitchPortNetworksListRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("GET /openapi/v1/{omadacId}/sites/{siteId}/switches/{switchMac}/networks-detail", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"data": []map[string]any{{"name": "IOT", "vlan": 10}}})
	}))
	cs := newSession(t, mcpkit.Options{ReadOnly: true}, switchVlanTools(b)...)

	for _, tc := range []struct {
		name  string
		args  map[string]any
		query string
	}{
		{"default paging", map[string]any{"site_id": "site-1", "switch_mac": "A8-29-48-EE-EB-1D"}, "page=1&pageSize=100"},
		{"explicit paging", map[string]any{"site_id": "site-1", "switch_mac": "A8-29-48-EE-EB-1D", "page": 2, "page_size": 5}, "page=2&pageSize=5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(fake.Requests())
			text := callMgmt(t, cs, "omada_switch_port_networks_list", tc.args)
			if !strings.Contains(text, `"name":"IOT"`) {
				t.Errorf("content %q does not carry the network row", text)
			}
			req := entryFor(t, fake.Requests()[before:], "/openapi/v1/"+omadacConfigured+"/sites/site-1/switches/A8-29-48-EE-EB-1D/networks-detail")
			if req.Method != http.MethodGet || req.Query != tc.query {
				t.Errorf("request = %s ?%s, want GET ?%s", req.Method, req.Query, tc.query)
			}
		})
	}
}

// TestSwitchNetworkEnableRoundTrip pins omada_switch_network_enable: the
// POST goes to the batch endpoint (the only one that honors status) with
// exactly one entry, and enable false is sent, not omitted.
func TestSwitchNetworkEnableRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("POST /openapi/v1/{omadacId}/sites/{siteId}/switches/{switchMac}/networks", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, nil)
	}))
	cs := newSession(t, mcpkit.Options{ReadOnly: false}, switchVlanTools(b)...)

	for _, tc := range []struct {
		enable bool
		want   string
	}{
		{false, `{"applyList":[{"id":"net-default","status":false,"vlan":1}]}`},
		{true, `{"applyList":[{"id":"net-default","status":true,"vlan":1}]}`},
	} {
		before := len(fake.Requests())
		callMgmt(t, cs, "omada_switch_network_enable", map[string]any{
			"site_id": "site-1", "switch_mac": "60-83-E7-57-51-49", "network_id": "net-default", "vlan": 1, "enable": tc.enable,
		})
		req := entryFor(t, fake.Requests()[before:], "/openapi/v1/"+omadacConfigured+"/sites/site-1/switches/60-83-E7-57-51-49/networks")
		if req.Method != http.MethodPost {
			t.Errorf("enable=%v: method = %q, want POST", tc.enable, req.Method)
		}
		if got := strings.TrimSpace(string(req.Body)); got != tc.want {
			t.Errorf("enable=%v: body = %s, want %s", tc.enable, got, tc.want)
		}
	}
}

// TestSwitchVlanToolsReadOnlyGating pins that read-only mode hides the
// write tool and keeps the list tool.
func TestSwitchVlanToolsReadOnlyGating(t *testing.T) {
	b, _ := newBase(t)
	cs := newSession(t, mcpkit.Options{ReadOnly: true}, switchVlanTools(b)...)
	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 1 || listed.Tools[0].Name != "omada_switch_port_networks_list" {
		t.Errorf("read-only tools = %+v, want only omada_switch_port_networks_list", listed.Tools)
	}
}

// TestSwitchVlanToolsInvalidArgs pins that a missing argument is an error
// and sends no request. A missing enable must not count as false.
func TestSwitchVlanToolsInvalidArgs(t *testing.T) {
	b, fake := newBase(t)
	cs := newSession(t, mcpkit.Options{ReadOnly: false}, switchVlanTools(b)...)
	const list, enable = "omada_switch_port_networks_list", "omada_switch_network_enable"

	for _, tc := range []struct {
		name   string
		args   map[string]any
		wantIn string
	}{
		{list, map[string]any{"switch_mac": "AA"}, "site_id is required"},
		{list, map[string]any{"site_id": "s"}, "switch_mac is required"},
		{enable, map[string]any{"switch_mac": "AA", "network_id": "n", "vlan": 1, "enable": false}, "site_id is required"},
		{enable, map[string]any{"site_id": "s", "network_id": "n", "vlan": 1, "enable": false}, "switch_mac is required"},
		{enable, map[string]any{"site_id": "s", "switch_mac": "AA", "vlan": 1, "enable": false}, "network_id is required"},
		{enable, map[string]any{"site_id": "s", "switch_mac": "AA", "network_id": "n", "enable": false}, "vlan must be"},
		{enable, map[string]any{"site_id": "s", "switch_mac": "AA", "network_id": "n", "vlan": 4095, "enable": false}, "vlan must be"},
		{enable, map[string]any{"site_id": "s", "switch_mac": "AA", "network_id": "n", "vlan": 1}, "enable is required"},
	} {
		t.Run(tc.name+"/"+tc.wantIn, func(t *testing.T) {
			before := len(fake.Requests())
			result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
			if err == nil {
				text, _ := toolText(result)
				t.Fatalf("not a tool error, content %q", text)
			}
			if !strings.Contains(err.Error(), tc.wantIn) {
				t.Errorf("tool error %q does not contain %q", err, tc.wantIn)
			}
			if after := len(fake.Requests()); after != before {
				t.Errorf("invalid call sent %d request(s)", after-before)
			}
		})
	}
}
