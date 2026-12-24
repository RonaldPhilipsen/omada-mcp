// Package tools_test pins the management VLAN and management access tools
// of the switch, ap and device groups. Each test drives a real mcpkit
// server over the SDK's in-memory transport pair against a real fake
// controller (no mocks of the client or the transport).
package tools_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RonaldPhilipsen/omada-mcp/internal/fakectrl"
	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
	"github.com/RonaldPhilipsen/omada-mcp/internal/tools"
)

func allMgmtTools(b *tools.Base) []mcpkit.Tool {
	return []mcpkit.Tool{
		b.SwitchNetworksList(), b.SwitchNetworkModify(),
		b.ApVlanGet(), b.ApVlanModify(), b.ApIPSettingGet(), b.ApIPSettingModify(),
		b.DeviceAccessMgmtGet(), b.DeviceAccessMgmtModify(), b.SSHSettingGet(), b.SSHSettingModify(),
	}
}

// callMgmt calls one tool and fails the test on a transport or tool error.
func callMgmt(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	result, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	text, isError := toolText(result)
	if isError {
		t.Fatalf("%s errored: %s", name, text)
	}
	return text
}

// TestSwitchNetworksListRoundTrip pins omada_switch_networks_list: GET
// .../switches/{switchMac}/networks with the default paging, and the
// management VLAN flag comes back.
func TestSwitchNetworksListRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("GET /openapi/v1/{omadacId}/sites/{siteId}/switches/{switchMac}/networks", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{
			"currentPage": 1, "currentSize": 100, "totalRows": 1,
			"data": []map[string]any{{"id": "net-mgmt", "vlan": 99, "mode": 0, "mvlan": true, "ip": map[string]any{"mode": 1}}},
		})
	}))

	cs := newSession(t, mcpkit.Options{ReadOnly: true}, allMgmtTools(b)...)
	text := callMgmt(t, cs, "omada_switch_networks_list", map[string]any{"site_id": "site-1", "switch_mac": "A8-29-48-EE-EB-1D"})
	var got struct {
		Data []struct {
			ID    string `json:"id"`
			Mvlan bool   `json:"mvlan"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("content %q is not JSON: %v", text, err)
	}
	if len(got.Data) != 1 || got.Data[0].ID != "net-mgmt" || !got.Data[0].Mvlan {
		t.Errorf("decoded data = %+v, want net-mgmt as management VLAN", got.Data)
	}
	req := entryFor(t, fake.Requests(), "/openapi/v1/"+omadacConfigured+"/sites/site-1/switches/A8-29-48-EE-EB-1D/networks")
	if req.Method != http.MethodGet || req.Query != "page=1&pageSize=100" {
		t.Errorf("request = %s ?%s, want GET ?page=1&pageSize=100", req.Method, req.Query)
	}
}

// TestSwitchNetworkModifyRoundTrip pins omada_switch_network_modify: the
// network ID goes into the POST path and the body mirrors
// switch.OswNetworkOpenApi with mvlan and a DHCP IP setting.
func TestSwitchNetworkModifyRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("POST /openapi/v1/{omadacId}/sites/{siteId}/switches/{switchMac}/networks/{networkId}", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"id": "net-mgmt"})
	}))

	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
	callMgmt(t, cs, "omada_switch_network_modify", map[string]any{
		"site_id":    "site-1",
		"switch_mac": "A8-29-48-EE-EB-1D",
		"network_id": "net-mgmt",
		"body":       map[string]any{"id": "net-mgmt", "vlan": 99, "mode": 0, "mvlan": true, "ip": map[string]any{"mode": 1}},
	})
	req := entryFor(t, fake.Requests(), "/openapi/v1/"+omadacConfigured+"/sites/site-1/switches/A8-29-48-EE-EB-1D/networks/net-mgmt")
	if req.Method != http.MethodPost {
		t.Errorf("method = %q, want POST", req.Method)
	}
	var sent struct {
		ID    string `json:"id"`
		Vlan  int    `json:"vlan"`
		Mvlan bool   `json:"mvlan"`
		IP    struct {
			Mode *int `json:"mode"`
		} `json:"ip"`
	}
	if err := json.Unmarshal(req.Body, &sent); err != nil {
		t.Fatalf("request body %q is not JSON: %v", req.Body, err)
	}
	if sent.ID != "net-mgmt" || sent.Vlan != 99 || !sent.Mvlan || sent.IP.Mode == nil || *sent.IP.Mode != 1 {
		t.Errorf("sent body = %s, want net-mgmt VLAN 99 as management VLAN with ip.mode 1", req.Body)
	}
}

// TestApVlanRoundTrip pins omada_ap_vlan_get and omada_ap_vlan_modify: both
// use the v2 .../aps/{apMac}/vlan path, the modify is a PUT and the body
// mirrors ap.UpdateApVlanOpenApiVO.
func TestApVlanRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("GET /openapi/v2/{omadacId}/sites/{siteId}/aps/{apMac}/vlan", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"mvlanSetting": map[string]any{"mode": 0, "lanNetworkId": "net-default"}})
	}))
	mux.Handle("PUT /openapi/v2/{omadacId}/sites/{siteId}/aps/{apMac}/vlan", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"mvlanSetting": map[string]any{"mode": 1, "lanNetworkId": "net-mgmt"}})
	}))
	path := "/openapi/v2/" + omadacConfigured + "/sites/site-1/aps/aa-bb-cc-dd-ee-01/vlan"

	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
	text := callMgmt(t, cs, "omada_ap_vlan_get", map[string]any{"site_id": "site-1", "ap_mac": "aa-bb-cc-dd-ee-01"})
	if !strings.Contains(text, "net-default") {
		t.Errorf("get content = %q, want the current management VLAN", text)
	}
	if req := entryFor(t, fake.Requests(), path); req.Method != http.MethodGet {
		t.Errorf("get method = %q, want GET", req.Method)
	}

	before := len(fake.Requests())
	callMgmt(t, cs, "omada_ap_vlan_modify", map[string]any{
		"site_id": "site-1",
		"ap_mac":  "aa-bb-cc-dd-ee-01",
		"body":    map[string]any{"mvlanSetting": map[string]any{"mode": 1, "lanNetworkId": "net-mgmt"}},
	})
	req := entryFor(t, fake.Requests()[before:], path)
	if req.Method != http.MethodPut {
		t.Errorf("modify method = %q, want PUT", req.Method)
	}
	if got := strings.TrimSpace(string(req.Body)); got != `{"mvlanSetting":{"lanNetworkId":"net-mgmt","mode":1}}` {
		t.Errorf("modify body = %s, want only mvlanSetting mode 1 on net-mgmt", got)
	}
}

// TestApIPSettingRoundTrip pins omada_ap_ip_setting_get and
// omada_ap_ip_setting_modify: GET and PATCH .../aps/{apMac}/ip-setting with
// a body that mirrors ap.ApIPSetting.
func TestApIPSettingRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("GET /openapi/v1/{omadacId}/sites/{siteId}/aps/{apMac}/ip-setting", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"mode": "dhcp"})
	}))
	mux.Handle("PATCH /openapi/v1/{omadacId}/sites/{siteId}/aps/{apMac}/ip-setting", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, nil)
	}))
	path := "/openapi/v1/" + omadacConfigured + "/sites/site-1/aps/aa-bb-cc-dd-ee-01/ip-setting"

	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
	if text := callMgmt(t, cs, "omada_ap_ip_setting_get", map[string]any{"site_id": "site-1", "ap_mac": "aa-bb-cc-dd-ee-01"}); !strings.Contains(text, "dhcp") {
		t.Errorf("get content = %q, want mode dhcp", text)
	}

	before := len(fake.Requests())
	callMgmt(t, cs, "omada_ap_ip_setting_modify", map[string]any{
		"site_id": "site-1",
		"ap_mac":  "aa-bb-cc-dd-ee-01",
		"body": map[string]any{"mode": "Static", "staticIpSetting": map[string]any{
			"configIp": "172.16.99.10", "configMask": "255.255.255.0", "configGate": "172.16.99.1",
		}},
	})
	req := entryFor(t, fake.Requests()[before:], path)
	if req.Method != http.MethodPatch {
		t.Errorf("modify method = %q, want PATCH", req.Method)
	}
	var sent struct {
		Mode   string `json:"mode"`
		Static struct {
			ConfigIP string `json:"configIp"`
		} `json:"staticIpSetting"`
	}
	if err := json.Unmarshal(req.Body, &sent); err != nil {
		t.Fatalf("request body %q is not JSON: %v", req.Body, err)
	}
	if sent.Mode != "static" || sent.Static.ConfigIP != "172.16.99.10" {
		t.Errorf("sent body = %s, want static 172.16.99.10", req.Body)
	}
}

// TestDeviceAccessMgmtRoundTrip pins omada_device_access_mgmt_get and
// omada_device_access_mgmt_modify: GET and PATCH /device-mgmt, with all
// three fields in the body.
func TestDeviceAccessMgmtRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("GET /openapi/v1/{omadacId}/device-mgmt", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"appDiscovery": true, "webControlHttp": true, "webControlHttps": true})
	}))
	mux.Handle("PATCH /openapi/v1/{omadacId}/device-mgmt", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, nil)
	}))
	path := "/openapi/v1/" + omadacConfigured + "/device-mgmt"

	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
	if text := callMgmt(t, cs, "omada_device_access_mgmt_get", map[string]any{}); !strings.Contains(text, "webControlHttps") {
		t.Errorf("get content = %q, want the access setting", text)
	}

	before := len(fake.Requests())
	callMgmt(t, cs, "omada_device_access_mgmt_modify", map[string]any{
		"body": map[string]any{"appDiscovery": true, "webControlHttp": false, "webControlHttps": true},
	})
	req := entryFor(t, fake.Requests()[before:], path)
	if req.Method != http.MethodPatch {
		t.Errorf("modify method = %q, want PATCH", req.Method)
	}
	if got := strings.TrimSpace(string(req.Body)); got != `{"appDiscovery":true,"webControlHttp":false,"webControlHttps":true}` {
		t.Errorf("modify body = %s", got)
	}
}

// TestSSHSettingRoundTrip pins omada_ssh_setting_get and
// omada_ssh_setting_modify: without gateway_mac the site endpoint
// (/sites/{siteId}/ssh) is used, with gateway_mac the gateway endpoint
// (.../gateways/{gatewayMac}/config/services/ssh); both are PUTs.
func TestSSHSettingRoundTrip(t *testing.T) {
	b, fake := newBase(t)
	mux := fake.Handler().(*http.ServeMux)
	mux.Handle("GET /openapi/v1/{omadacId}/sites/{siteId}/ssh", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fakectrl.EnvelopeJSON(w, 0, map[string]any{"sshEnable": true, "sshServerPort": 22, "layer3Access": false})
	}))
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fakectrl.EnvelopeJSON(w, 0, nil) })
	mux.Handle("PUT /openapi/v1/{omadacId}/sites/{siteId}/ssh", ok)
	mux.Handle("PUT /openapi/v1/{omadacId}/sites/{siteId}/gateways/{gatewayMac}/config/services/ssh", ok)

	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
	if text := callMgmt(t, cs, "omada_ssh_setting_get", map[string]any{"site_id": "site-1"}); !strings.Contains(text, "sshEnable") {
		t.Errorf("get content = %q, want the SSH setting", text)
	}

	for _, tc := range []struct {
		gatewayMac string
		path       string
	}{
		{"", "/openapi/v1/" + omadacConfigured + "/sites/site-1/ssh"},
		{"50-3D-D1-00-00-01", "/openapi/v1/" + omadacConfigured + "/sites/site-1/gateways/50-3D-D1-00-00-01/config/services/ssh"},
	} {
		args := map[string]any{"site_id": "site-1", "body": map[string]any{"sshEnable": false, "layer3Access": true}}
		if tc.gatewayMac != "" {
			args["gateway_mac"] = tc.gatewayMac
		}
		before := len(fake.Requests())
		callMgmt(t, cs, "omada_ssh_setting_modify", args)
		req := entryFor(t, fake.Requests()[before:], tc.path)
		if req.Method != http.MethodPut {
			t.Errorf("%s: method = %q, want PUT", tc.path, req.Method)
		}
		if got := strings.TrimSpace(string(req.Body)); got != `{"layer3Access":true,"sshEnable":false}` {
			t.Errorf("%s: body = %s, want sshEnable false and layer3Access true", tc.path, got)
		}
	}
}

// TestApIPSettingModifySendsLowercaseMode pins the mode spelling: the
// controller accepts only "dhcp" and "static" (API error -1001 otherwise),
// so both spellings are valid input and the lowercase one is sent.
func TestApIPSettingModifySendsLowercaseMode(t *testing.T) {
	for _, tc := range []struct{ mode, want string }{
		{"dhcp", "dhcp"},
		{"DHCP", "dhcp"},
		{"static", "static"},
		{"Static", "static"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			b, fake := newBase(t)
			mux := fake.Handler().(*http.ServeMux)
			mux.Handle("PATCH /openapi/v1/{omadacId}/sites/{siteId}/aps/{apMac}/ip-setting", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fakectrl.EnvelopeJSON(w, 0, nil)
			}))
			body := map[string]any{"mode": tc.mode}
			if tc.want == "static" {
				body["staticIpSetting"] = map[string]any{
					"configIp": "172.16.99.10", "configMask": "255.255.255.0", "configGate": "172.16.99.1",
				}
			}

			cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
			callMgmt(t, cs, "omada_ap_ip_setting_modify", map[string]any{"site_id": "site-1", "ap_mac": "aa-bb-cc-dd-ee-01", "body": body})
			req := entryFor(t, fake.Requests(), "/openapi/v1/"+omadacConfigured+"/sites/site-1/aps/aa-bb-cc-dd-ee-01/ip-setting")
			var sent struct {
				Mode string `json:"mode"`
			}
			if err := json.Unmarshal(req.Body, &sent); err != nil {
				t.Fatalf("request body %q is not JSON: %v", req.Body, err)
			}
			if sent.Mode != tc.want {
				t.Errorf("sent mode = %q, want %q", sent.Mode, tc.want)
			}
		})
	}
}

// TestSwitchNetworkModifyIpv6 pins the ipv6 field: an entry copied from
// omada_switch_networks_list can hold "ipv6": {}, which the controller
// refuses (API error -1001), so an empty object is dropped. A filled one
// is sent.
func TestSwitchNetworkModifyIpv6(t *testing.T) {
	for _, tc := range []struct {
		name string
		ipv6 map[string]any
		want string
	}{
		{"empty is dropped", map[string]any{}, ""},
		{"filled is sent", map[string]any{"mode": "dynamic"}, `{"mode":"dynamic"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, fake := newBase(t)
			mux := fake.Handler().(*http.ServeMux)
			mux.Handle("POST /openapi/v1/{omadacId}/sites/{siteId}/switches/{switchMac}/networks/{networkId}", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fakectrl.EnvelopeJSON(w, 0, map[string]any{"id": "net-mgmt"})
			}))

			cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
			callMgmt(t, cs, "omada_switch_network_modify", map[string]any{
				"site_id":    "site-1",
				"switch_mac": "A8-29-48-EE-EB-1D",
				"network_id": "net-mgmt",
				"body":       map[string]any{"id": "net-mgmt", "vlan": 99, "mode": 0, "mvlan": true, "ip": map[string]any{"mode": 1}, "ipv6": tc.ipv6},
			})
			req := entryFor(t, fake.Requests(), "/openapi/v1/"+omadacConfigured+"/sites/site-1/switches/A8-29-48-EE-EB-1D/networks/net-mgmt")
			var sent map[string]json.RawMessage
			if err := json.Unmarshal(req.Body, &sent); err != nil {
				t.Fatalf("request body %q is not JSON: %v", req.Body, err)
			}
			if got := string(sent["ipv6"]); got != tc.want {
				t.Errorf("sent ipv6 = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMgmtBodyValidation pins the checks that run before any HTTP: bodies
// that would send zero values for always-sent fields, or that would leave
// a device without a management address, are tool errors.
func TestMgmtBodyValidation(t *testing.T) {
	b, fake := newBase(t)
	cs := newSession(t, mcpkit.Options{ReadOnly: false}, allMgmtTools(b)...)
	sw := map[string]any{"site_id": "site-1", "switch_mac": "A8-29-48-EE-EB-1D", "network_id": "net-mgmt"}
	with := func(base map[string]any, body map[string]any) map[string]any {
		out := map[string]any{"body": body}
		for k, v := range base {
			out[k] = v
		}
		return out
	}
	ap := map[string]any{"site_id": "site-1", "ap_mac": "aa-bb-cc-dd-ee-01"}

	cases := []struct {
		name   string
		args   map[string]any
		wantIn string
	}{
		{"omada_switch_network_modify", with(sw, map[string]any{"mvlan": true}), "body.id is required"},
		{"omada_switch_network_modify", with(sw, map[string]any{"id": "net-other", "vlan": 99}), "does not match network_id"},
		{"omada_switch_network_modify", with(sw, map[string]any{"id": "net-mgmt", "mvlan": true}), "body.vlan must be"},
		{"omada_switch_network_modify", with(sw, map[string]any{"id": "net-mgmt", "vlan": 99, "mvlan": true}), "body.ip is required"},
		{"omada_switch_network_modify", with(sw, map[string]any{"id": "net-mgmt", "vlan": 99, "mvlan": true, "ip": map[string]any{"mode": 0}}), "body.ip.ip and body.ip.netmask"},
		{"omada_ap_vlan_modify", with(ap, map[string]any{}), "body.mvlanSetting is required"},
		{"omada_ap_vlan_modify", with(ap, map[string]any{"mvlanSetting": map[string]any{"mode": 1}}), "lanNetworkId is required"},
		{"omada_ap_vlan_modify", with(ap, map[string]any{"mvlanSetting": map[string]any{"mode": 2}}), "must be 0 (Default) or 1 (Custom)"},
		{"omada_ap_ip_setting_modify", with(ap, map[string]any{"mode": "pppoe"}), "must be \"dhcp\" or \"static\""},
		{"omada_ap_ip_setting_modify", with(ap, map[string]any{"mode": "static"}), "configMask and configGate are required"},
		{"omada_ap_ip_setting_modify", with(ap, map[string]any{"mode": "Static", "staticIpSetting": map[string]any{"configIp": "172.16.99.10"}}), "configMask and configGate are required"},
		{"omada_device_access_mgmt_modify", map[string]any{"body": map[string]any{"webControlHttps": false}}, "body.webControlHttp is required"},
		{"omada_device_access_mgmt_modify", map[string]any{"body": map[string]any{"appDiscovery": true, "webControlHttp": true, "webControlHttps": false}}, "needs body.webControlHttps true"},
		{"omada_ssh_setting_modify", map[string]any{"site_id": "site-1", "body": map[string]any{"layer3Access": true}}, "body.sshEnable is required"},
		{"omada_ssh_setting_modify", map[string]any{"site_id": "site-1", "body": map[string]any{"sshEnable": true, "sshServerPort": 80}}, "22 or 1025-65535"},
	}
	for _, tc := range cases {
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

// TestMgmtReadOnlyGating pins gating: in read-only mode the get and list
// tools are present and every modify tool is absent.
func TestMgmtReadOnlyGating(t *testing.T) {
	b, _ := newBase(t)
	cs := newSession(t, mcpkit.Options{ReadOnly: true}, allMgmtTools(b)...)
	listed, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, tl := range listed.Tools {
		seen[tl.Name] = true
	}
	for _, want := range []string{"omada_switch_networks_list", "omada_ap_vlan_get", "omada_ap_ip_setting_get", "omada_device_access_mgmt_get", "omada_ssh_setting_get"} {
		if !seen[want] {
			t.Errorf("read-only: read tool %s missing, listed = %v", want, seen)
		}
	}
	for _, bad := range []string{"omada_switch_network_modify", "omada_ap_vlan_modify", "omada_ap_ip_setting_modify", "omada_device_access_mgmt_modify", "omada_ssh_setting_modify"} {
		if seen[bad] {
			t.Errorf("read-only: mutating tool %s exposed", bad)
		}
	}
}
