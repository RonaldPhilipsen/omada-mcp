package tools_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RonaldPhilipsen/omada-mcp/internal/fakectrl"
	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
	"github.com/RonaldPhilipsen/omada-mcp/internal/tools"
)

func allGatewayTools(b *tools.Base) []mcpkit.Tool {
	return []mcpkit.Tool{
		b.PortForwardList(), b.PortForwardCreate(), b.PortForwardModify(), b.PortForwardDelete(),
		b.UpnpSettingGet(), b.UpnpSettingModify(),
		b.AttackDefenseSettingGet(), b.AttackDefenseSettingModify(),
	}
}

func portForwardArgs() map[string]any {
	return map[string]any{
		"name": "web", "status": false, "dMZ": false, "from": 0, "forwardIp": "192.0.2.10",
		"externalPort": "443", "forwardPort": "8443", "protocol": 1,
	}
}

func attackDefenseArgs() map[string]any {
	args := map[string]any{}
	for _, name := range []string{
		"tcpConnEnable", "udpConnEnable", "icmpConnEnable", "tcpSrcEnable", "udpSrcEnable", "icmpSrcEnable",
		"tcpScanEnable", "pingDeathEnable", "largePingEnable", "pingWanEnable",
		"winNukeAttackEnable", "tcpFinNoAckEnable", "tcpSynFinEnable", "specifiedOptionEnable",
	} {
		args[name] = false
	}
	return args
}

// TestGatewayToolsRoundTrip pins the method, the path and the body of the
// port forwarding, UPnP and attack defense tools.
func TestGatewayToolsRoundTrip(t *testing.T) {
	const base = "/openapi/v1/" + omadacConfigured + "/sites/site-1/"
	for _, tc := range []struct {
		tool, method, path string
		args, body         map[string]any
	}{
		{"omada_port_forward_list", http.MethodGet, base + "nat/port-forwardings", nil, nil},
		{"omada_port_forward_create", http.MethodPost, base + "nat/port-forwardings", nil, portForwardArgs()},
		{"omada_port_forward_modify", http.MethodPut, base + "nat/port-forwardings/pf-1", map[string]any{"port_forwarding_id": "pf-1"}, portForwardArgs()},
		{"omada_port_forward_delete", http.MethodDelete, base + "nat/port-forwardings/pf-1", map[string]any{"port_forwarding_id": "pf-1"}, nil},
		{"omada_upnp_setting_get", http.MethodGet, base + "upnp", nil, nil},
		{"omada_upnp_setting_modify", http.MethodPut, base + "upnp", nil, map[string]any{"enable": false}},
		{"omada_attack_defense_setting_get", http.MethodGet, base + "attack-defense", nil, nil},
		{"omada_attack_defense_setting_modify", http.MethodPatch, base + "attack-defense", nil, attackDefenseArgs()},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			b, fake := newBase(t)
			mux := fake.Handler().(*http.ServeMux)
			mux.Handle(tc.method+" "+tc.path, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fakectrl.EnvelopeJSON(w, 0, nil)
			}))
			cs := newSession(t, mcpkit.Options{ReadOnly: false}, allGatewayTools(b)...)
			args := map[string]any{"site_id": "site-1"}
			maps.Copy(args, tc.args)
			if tc.body != nil {
				args["body"] = tc.body
			}
			result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: args})
			if err != nil {
				t.Fatalf("CallTool: %v", err)
			}
			if text, isError := toolText(result); isError {
				t.Fatalf("%s errored: %s", tc.tool, text)
			}
			req := entryFor(t, fake.Requests(), tc.path)
			if req.Method != tc.method {
				t.Errorf("method = %q, want %q", req.Method, tc.method)
			}
			if tc.body == nil {
				return
			}
			var sent map[string]any
			if err := json.Unmarshal(req.Body, &sent); err != nil {
				t.Fatalf("request body %q is not JSON: %v", req.Body, err)
			}
			for name := range tc.body {
				if _, ok := sent[name]; !ok {
					t.Errorf("sent body has no %s: %v", name, sent)
				}
			}
		})
	}
}

// TestGatewayToolsMissingField makes sure that a body without a required
// field never goes out.
func TestGatewayToolsMissingField(t *testing.T) {
	b, fake := newBase(t)
	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allGatewayTools(b)...)
	refused := func(tool, field string, body map[string]any) {
		args := map[string]any{"site_id": "site-1", "body": body}
		if tool == "omada_port_forward_modify" {
			args["port_forwarding_id"] = "pf-1"
		}
		_, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err == nil || !strings.Contains(err.Error(), "body."+field+" is required") {
			t.Errorf("%s without %s: err = %v, want a refusal that names the field", tool, field, err)
		}
	}
	for _, tool := range []string{"omada_port_forward_create", "omada_port_forward_modify"} {
		for field := range portForwardArgs() {
			body := portForwardArgs()
			delete(body, field)
			refused(tool, field, body)
		}
		limited := portForwardArgs()
		limited["from"] = 1
		refused(tool, "limitedAddresses", limited)
	}
	for field := range attackDefenseArgs() {
		body := attackDefenseArgs()
		delete(body, field)
		refused("omada_attack_defense_setting_modify", field, body)
	}
	refused("omada_upnp_setting_modify", "enable", map[string]any{})
	for _, req := range fake.Requests() {
		if strings.Contains(req.Path, "/sites/") {
			t.Errorf("unexpected request %s %s", req.Method, req.Path)
		}
	}
}
