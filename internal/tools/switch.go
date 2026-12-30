package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RonaldPhilipsen/omada/cloud/client"
	"github.com/RonaldPhilipsen/omada/cloud/lan"
	switchpkg "github.com/RonaldPhilipsen/omada/cloud/switch"

	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
)

// switchPortBodyDesc documents the OswPortSettingVO fields that matter
// for the common port changes.
const switchPortBodyDesc = "Port settings; mirrors the Omada request type switch.OswPortSettingVO. " +
	"profileId (required for a single port; IDs from omada_lan_profiles_list). " +
	"To set the untagged (native) network of a port: profileVlanOverrideEnable true and nativeNetworkId (a LAN network ID from omada_lan_networks_list), " +
	"optionally networkTagsSetting (0=allow all, 1=block all, 2=custom) with tagNetworkIds. " +
	"Other common fields: name, poe (0=off, 1=on), profileOverrideEnable, portIsolationEnable, linkSpeed, duplex. " +
	"To turn a port off or on, use omada_switch_port_enable, not disable here: in a live test, disable true and then false through this PATCH did not take the link down, and the cause is not known."

// SwitchPortsOverview returns the omada_switch_ports_overview tool: every
// switch port in the site with its profile, networks and link state.
func (b *Base) SwitchPortsOverview() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_switch_ports_overview",
		Description: "List the ports of all switches in the site with paging: switch MAC, port number, name, profile, native and tagged networks, and link state. Use it to find the switch_mac and port for omada_switch_port_modify.",
		Group:       "switch",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to list switch ports for (required)."),
				"page":      prop("integer", "Page number, starting at 1 (default 1)."),
				"page_size": prop("integer", "Entries per page, 1-1000 (default 100)."),
			}, "site_id")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[aclListIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			page, pageSize := in.Page, in.PageSize
			if page == 0 {
				page = 1
			}
			if pageSize == 0 {
				pageSize = 100
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().GetGridSwitchesPortsOverview(ctx, omadacID, in.SiteID, &switchpkg.GetGridSwitchesPortsOverviewParams{
					Page:     int32(page),
					PageSize: int32(pageSize),
				})
			})
		},
	}
}

// LanProfilesList returns the omada_lan_profiles_list tool: the switch
// port profiles (Omada: Settings → Wired Networks → LAN → Profiles).
func (b *Base) LanProfilesList() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_lan_profiles_list",
		Description: "List the site's switch port profiles (LAN profiles) with paging. A profile sets a port's native network, tagged networks and other port settings; omada_switch_port_modify needs a profileId from this list.",
		Group:       "switch",
		Register: func(t *mcp.Tool) {
			t.InputSchema = aclListSchema()
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[aclListIn](args)
			if err != nil {
				return nil, err
			}
			page, pageSize, err := validateAclList(in)
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().GetLanProfileList(ctx, omadacID, in.SiteID, &lan.GetLanProfileListParams{
					Page:     int32(page),
					PageSize: int32(pageSize),
				})
			})
		},
	}
}

// lanProfileBodyDesc documents the LanProfileConfigOpenApiVO fields.
const lanProfileBodyDesc = "body mirrors the Omada request type lan.LanProfileConfigOpenApiVO. " +
	"name (1 to 128 characters) and nativeNetworkId (the untagged network, a LAN network ID from omada_lan_networks_list) are required. " +
	"tagNetworkIds: list of the tagged network IDs; untagNetworkIds: list of extra untagged network IDs; the native network must be in neither list. " +
	"The controller also needs poe (0=off, 1=on, 2=do not modify), dot1x (0=force unauthorized, 1=force authorized, 2=auto), portIsolationEnable, lldpMedEnable, bandWidthCtrlType (0=off, 1=rate limit, 2=storm control), spanningTreeEnable and loopbackDetectEnable. " +
	"Copy them from a similar profile in omada_lan_profiles_list. "

// lanProfileBody checks that the body has every field that the controller
// needs. Without this check, a missing field goes out as 0 or false, and for
// dot1x 0 means that no device on the port gets access.
func lanProfileBody(raw json.RawMessage) (lan.LanProfileConfigOpenApiVO, error) {
	var body lan.LanProfileConfigOpenApiVO
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return body, fmt.Errorf("body is required and must be an object")
	}
	for _, name := range []string{
		"name", "nativeNetworkId", "poe", "dot1x", "portIsolationEnable", "lldpMedEnable",
		"bandWidthCtrlType", "spanningTreeEnable", "loopbackDetectEnable",
	} {
		if v, ok := fields[name]; !ok || string(v) == "null" || string(v) == `""` {
			return body, fmt.Errorf("body.%s is required", name)
		}
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return body, fmt.Errorf("body: %w", err)
	}
	return body, nil
}

// LanProfileCreate returns the omada_lan_profile_create tool.
func (b *Base) LanProfileCreate() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_lan_profile_create",
		Description: "Create a switch port profile (LAN profile). It changes no port; to use it, set its ID as profileId with omada_switch_port_modify. " + lanProfileBodyDesc,
		Group:       "switch",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to create the profile in (required)."),
				"body":      prop("object", "Profile; mirrors the Omada request type lan.LanProfileConfigOpenApiVO."),
			}, "site_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID string          `json:"site_id"`
				Body   json.RawMessage `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			body, err := lanProfileBody(in.Body)
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().CreateLanProfile(ctx, omadacID, in.SiteID, body)
			})
		},
	}
}

// LanProfileModify returns the omada_lan_profile_modify tool.
func (b *Base) LanProfileModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_lan_profile_modify",
		Description: "Modify a switch port profile (LAN profile); include the full profile, not just the changed fields. The change applies to every port that uses the profile, so a wrong network can cut off the devices on those ports. " + lanProfileBodyDesc,
		Group:       "switch",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the profile belongs to (required)."),
				"profile_id": prop("string", "The profile ID, from omada_lan_profiles_list (required)."),
				"body":       prop("object", "Profile; mirrors the Omada request type lan.LanProfileConfigOpenApiVO."),
			}, "site_id", "profile_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string          `json:"site_id"`
				ProfileID string          `json:"profile_id"`
				Body      json.RawMessage `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.ProfileID == "":
				return nil, fmt.Errorf("profile_id is required")
			}
			body, err := lanProfileBody(in.Body)
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().ModifyLanProfile(ctx, omadacID, in.SiteID, in.ProfileID, body)
			})
		},
	}
}

// LanProfileDelete returns the omada_lan_profile_delete tool.
func (b *Base) LanProfileDelete() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_lan_profile_delete",
		Description: "Delete a switch port profile (LAN profile). First make sure with omada_switch_ports_overview that no port uses it, because the API description does not say what happens to such a port.",
		Group:       "switch",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the profile belongs to (required)."),
				"profile_id": prop("string", "The profile ID, from omada_lan_profiles_list (required)."),
			}, "site_id", "profile_id")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string `json:"site_id"`
				ProfileID string `json:"profile_id"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.ProfileID == "":
				return nil, fmt.Errorf("profile_id is required")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().DeleteLanProfile(ctx, omadacID, in.SiteID, in.ProfileID)
			})
		},
	}
}

// SwitchPortModify returns the omada_switch_port_modify tool. The body
// mirrors the Omada request type switch.OswPortSettingVO.
func (b *Base) SwitchPortModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_switch_port_modify",
		Description: "Modify one switch port. " + switchPortBodyDesc,
		Group:       "switch",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the switch belongs to (required)."),
				"switch_mac": prop("string", "The switch MAC address, e.g. A8-29-48-EE-EB-1D (required)."),
				"port":       prop("string", "The port number on the switch, e.g. \"2\" (required)."),
				"body":       prop("object", "Port settings; mirrors the Omada request type switch.OswPortSettingVO."),
			}, "site_id", "switch_mac", "port", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string                     `json:"site_id"`
				SwitchMac string                     `json:"switch_mac"`
				Port      string                     `json:"port"`
				Body      switchpkg.OswPortSettingVO `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.SwitchMac == "":
				return nil, fmt.Errorf("switch_mac is required")
			case in.Port == "":
				return nil, fmt.Errorf("port is required")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().ModifySwitchPort(ctx, omadacID, in.SiteID, in.SwitchMac, in.Port, in.Body)
			})
		},
	}
}

// SwitchPortEnable returns the omada_switch_port_enable tool: turn one
// switch port off or on with the dedicated status endpoint (PUT
// .../ports/{port}/status, body switch.SwitchPortStatus).
func (b *Base) SwitchPortEnable() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_switch_port_enable",
		Description: "Turn one switch port off (enable false) or on (enable true). It calls the dedicated port status endpoint (Omada operation SetPortModeForGivenPort1, body switch.SwitchPortStatus, status 0=off, 1=on). " +
			"Turning a port off cuts the link of the device on it; to bounce a port, turn it off, wait, then turn it on. " +
			"Do not turn off the port that connects the controller or this server to the network.",
		Group:    "switch",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the switch belongs to (required)."),
				"switch_mac": prop("string", "The switch MAC address, e.g. A8-29-48-EE-EB-1D (required)."),
				"port":       prop("string", "The port number on the switch, e.g. \"2\" (required)."),
				"enable":     prop("boolean", "true turns the port on, false turns it off (required)."),
			}, "site_id", "switch_mac", "port", "enable")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string `json:"site_id"`
				SwitchMac string `json:"switch_mac"`
				Port      string `json:"port"`
				Enable    *bool  `json:"enable"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.SwitchMac == "":
				return nil, fmt.Errorf("switch_mac is required")
			case in.Port == "":
				return nil, fmt.Errorf("port is required")
			case in.Enable == nil:
				return nil, fmt.Errorf("enable is required (true or false)")
			}
			body := switchpkg.SwitchPortStatus{Status: 0}
			if *in.Enable {
				body.Status = 1
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().SetPortModeForGivenPort1(ctx, omadacID, in.SiteID, in.SwitchMac, in.Port, body)
			})
		},
	}
}

// ClientIpSettingModify returns the omada_client_ip_setting_modify tool:
// a fixed (reserved) IP address for one client. The body mirrors the
// Omada request type client.OpenApiClientIpSetting.
func (b *Base) ClientIpSettingModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_client_ip_setting_modify",
		Description: "Set or clear the fixed IP address (DHCP reservation) of one client. body mirrors the Omada request type client.OpenApiClientIpSetting: " +
			"useFixedAddr (bool, required), netId (LAN network ID from omada_lan_networks_list), ip (address inside that network). " +
			"Optional serverType, serverMac (the DHCP server, usually the gateway). Send useFixedAddr false to remove the reservation.",
		Group:    "client",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the client belongs to (required)."),
				"client_mac": prop("string", "The client MAC address, e.g. 8C-83-E8-95-46-AF (required)."),
				"body":       prop("object", "IP setting; mirrors the Omada request type client.OpenApiClientIpSetting."),
			}, "site_id", "client_mac", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string                        `json:"site_id"`
				ClientMac string                        `json:"client_mac"`
				Body      client.OpenApiClientIpSetting `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.ClientMac == "":
				return nil, fmt.Errorf("client_mac is required")
			case in.Body.UseFixedAddr && (in.Body.Ip == nil || *in.Body.Ip == "" || in.Body.NetId == nil || *in.Body.NetId == ""):
				return nil, fmt.Errorf("body.ip and body.netId are required when useFixedAddr is true")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Clients().ModifyClientIpSetting(ctx, omadacID, in.SiteID, in.ClientMac, in.Body)
			})
		},
	}
}

// mgmtVlanWarning is shared by every tool that moves a device's management
// address: a wrong value cuts the device off from the controller.
const mgmtVlanWarning = "WARNING: a wrong value can make the device unreachable for the controller; then it needs a local reset or console access. " +
	"Before you move a device to a management VLAN: the LAN network for that VLAN must exist (its ID comes from omada_lan_networks_list), " +
	"the switch port of the device's uplink must already carry that VLAN tagged (omada_switch_port_modify: networkTagsSetting 2 with the network in tagNetworkIds, or a profile from omada_lan_profiles_list that tags it), " +
	"the device must get a valid address on that VLAN (DHCP on the network, or a correct static address), and the controller must be reachable from that VLAN (routing and ACLs). " +
	"Change one device at a time, starting with the device farthest from the controller, and check that it is connected again (omada_device_list) before the next."

// switchNetworkBodyDesc documents the switch.OswNetworkOpenApi fields that
// matter for the management VLAN and the switch's own IP setting.
const switchNetworkBodyDesc = "body mirrors the Omada request type switch.OswNetworkOpenApi (one VLAN interface of the switch). " +
	"The body type always sends id, vlan, mode and mvlan, so this is not a safe partial update: get first with omada_switch_networks_list, copy the entry of that network, change only the fields you need and send the whole entry. " +
	"id is the LAN network ID (the same as network_id) and vlan its VLAN ID. " +
	"mvlan true makes this VLAN interface the management VLAN of the switch: the switch then talks to the controller from the address set in ip. " +
	"ip is the switch's own address on this VLAN: ip.mode 1=DHCP (optional fallback true with fallbackIp, fallbackMask, fallbackGate; useFixedAddr true with netId and dhcpIp for a DHCP reservation) " +
	"or ip.mode 0=static (ip, netmask, gateway, preDns, secDns). " +
	"The top-level mode is NOT the address mode: it is the DHCP service the switch runs on this VLAN (0=none, 1=DHCP server, 2=DHCP relay); keep 0 unless the switch should serve DHCP. " +
	"ipv6.mode is \"dynamic\" or \"static\"; an empty ipv6 object, as omada_switch_networks_list can return it, is left out because the controller refuses it. " +
	"status is ignored by this endpoint: use omada_switch_network_enable to turn the interface on or off. Error -33529 means the network cannot be turned off because it is the management VLAN."

// SwitchNetworksList returns the omada_switch_networks_list tool: the VLAN
// interfaces of one switch, with the management VLAN flag and IP setting
// (GET .../switches/{switchMac}/networks).
func (b *Base) SwitchNetworksList() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_switch_networks_list",
		Description: "List the VLAN interfaces of one switch with paging (Omada operation ListSwitchNetworks). Per entry: id (LAN network ID), name, vlan, " +
			"mvlan (true marks the management VLAN of the switch), ip (the switch's own address on that VLAN: ip.mode 0=static with ip/netmask/gateway, 1=DHCP), " +
			"mode (DHCP service on the VLAN: 0=none, 1=server, 2=relay), dhcpServer, dhcpRelay, ipv6. Use it to read the current management VLAN, and as the starting body for omada_switch_network_modify.",
		Group: "switch",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the switch belongs to (required)."),
				"switch_mac": prop("string", "The switch MAC address, e.g. A8-29-48-EE-EB-1D (required)."),
				"page":       prop("integer", "Page number, starting at 1 (default 1)."),
				"page_size":  prop("integer", "Entries per page, 1-1000 (default 100)."),
			}, "site_id", "switch_mac")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string `json:"site_id"`
				SwitchMac string `json:"switch_mac"`
				Page      int    `json:"page,omitempty"`
				PageSize  int    `json:"page_size,omitempty"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.SwitchMac == "":
				return nil, fmt.Errorf("switch_mac is required")
			}
			page, pageSize := in.Page, in.PageSize
			if page == 0 {
				page = 1
			}
			if pageSize == 0 {
				pageSize = 100
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().ListSwitchNetworks(ctx, omadacID, in.SiteID, in.SwitchMac, &switchpkg.ListSwitchNetworksParams{
					Page:     int32(page),
					PageSize: int32(pageSize),
				})
			})
		},
	}
}

// SwitchNetworkModify returns the omada_switch_network_modify tool: change
// one VLAN interface of a switch, including the management VLAN flag and
// the switch's IP setting (POST .../switches/{switchMac}/networks/{networkId}).
func (b *Base) SwitchNetworkModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_switch_network_modify",
		Description: "Modify one VLAN interface of a switch (Omada operation ModifySwitchNetwork). Use it to move the management VLAN of a switch and to set its IP setting (DHCP or static). " +
			switchNetworkBodyDesc + " " + mgmtVlanWarning,
		Group:    "switch",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the switch belongs to (required)."),
				"switch_mac": prop("string", "The switch MAC address, e.g. A8-29-48-EE-EB-1D (required)."),
				"network_id": prop("string", "The LAN network ID of the VLAN interface, from omada_switch_networks_list or omada_lan_networks_list (required)."),
				"body":       prop("object", "VLAN interface; mirrors the Omada request type switch.OswNetworkOpenApi. "+switchNetworkBodyDesc),
			}, "site_id", "switch_mac", "network_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string                      `json:"site_id"`
				SwitchMac string                      `json:"switch_mac"`
				NetworkID string                      `json:"network_id"`
				Body      switchpkg.OswNetworkOpenApi `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			if err := validateSwitchNetworkModify(in.SiteID, in.SwitchMac, in.NetworkID, &in.Body); err != nil {
				return nil, err
			}
			// The list tool can return "ipv6": {}. The body type would send
			// that as {"mode": ""}, which the controller refuses (-1001).
			if in.Body.Ipv6 != nil && *in.Body.Ipv6 == (switchpkg.OswIpv6SettingOpenApiVO{}) {
				in.Body.Ipv6 = nil
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().ModifySwitchNetwork(ctx, omadacID, in.SiteID, in.SwitchMac, in.NetworkID, in.Body)
			})
		},
	}
}

// validateSwitchNetworkModify rejects a body that would send zero values
// for the always-sent fields, or a management VLAN without an address.
func validateSwitchNetworkModify(siteID, switchMac, networkID string, body *switchpkg.OswNetworkOpenApi) error {
	switch {
	case siteID == "":
		return fmt.Errorf("site_id is required")
	case switchMac == "":
		return fmt.Errorf("switch_mac is required")
	case networkID == "":
		return fmt.Errorf("network_id is required")
	case body.Id == "":
		return fmt.Errorf("body.id is required: the body type always sends it, so send the full entry from omada_switch_networks_list")
	case body.Id != networkID:
		return fmt.Errorf("body.id %q does not match network_id %q", body.Id, networkID)
	case body.Vlan < 1 || body.Vlan > 4094:
		return fmt.Errorf("body.vlan must be the VLAN ID of the network (1-4094): the body type always sends it, so send the full entry from omada_switch_networks_list")
	case body.Mvlan && body.Ip == nil:
		return fmt.Errorf("body.ip is required when body.mvlan is true: set ip.mode 1 (DHCP) or ip.mode 0 (static) with ip, netmask and gateway")
	}
	if body.Ip != nil && body.Ip.Mode == 0 && (isEmpty(body.Ip.Ip) || isEmpty(body.Ip.Netmask)) {
		return fmt.Errorf("body.ip.ip and body.ip.netmask are required when body.ip.mode is 0 (static)")
	}
	return nil
}

// SwitchPortNetworksList returns the omada_switch_port_networks_list tool:
// the networks of one switch with the ports and LAGs that carry them
// (GET .../switches/{switchMac}/networks-detail).
func (b *Base) SwitchPortNetworksList() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_switch_port_networks_list",
		Description: "List the networks used on the ports and LAGs of one switch with paging, with the ports and LAGs of each network (Omada operation GetGridPortAndLagNetworksDetail). " +
			"Use it to read the custom tagged networks of a port: omada_switch_ports_overview shows networkTagsSetting 2 (custom) but not the networks in that list.",
		Group: "switch",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the switch belongs to (required)."),
				"switch_mac": prop("string", "The switch MAC address, e.g. A8-29-48-EE-EB-1D (required)."),
				"page":       prop("integer", "Page number, starting at 1 (default 1)."),
				"page_size":  prop("integer", "Entries per page, 1-1000 (default 100)."),
			}, "site_id", "switch_mac")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string `json:"site_id"`
				SwitchMac string `json:"switch_mac"`
				Page      int    `json:"page,omitempty"`
				PageSize  int    `json:"page_size,omitempty"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.SwitchMac == "":
				return nil, fmt.Errorf("switch_mac is required")
			}
			page, pageSize := in.Page, in.PageSize
			if page == 0 {
				page = 1
			}
			if pageSize == 0 {
				pageSize = 100
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().GetGridPortAndLagNetworksDetail(ctx, omadacID, in.SiteID, in.SwitchMac, &switchpkg.GetGridPortAndLagNetworksDetailParams{
					Page:     int32(page),
					PageSize: int32(pageSize),
				})
			})
		},
	}
}

// SwitchNetworkEnable returns the omada_switch_network_enable tool: turn
// one VLAN interface of a switch on or off. It uses the batch endpoint
// (POST .../switches/{switchMac}/networks), because the single-network
// endpoint ignores status.
func (b *Base) SwitchNetworkEnable() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_switch_network_enable",
		Description: "Turn one VLAN interface of a switch on (enable true) or off (enable false) (Omada operation BatchApplySwitchNetwork). omada_switch_network_modify cannot do this, because its endpoint ignores status. " +
			"Turning an interface off removes the switch's own address on that VLAN. " +
			"Read omada_switch_networks_list first: do not turn off the interface with mvlan true (the management VLAN), and make sure that no device uses the switch address on that VLAN as its gateway or DHCP server. " +
			"Error -33529 means the network cannot be turned off because it is the management VLAN.",
		Group:    "switch",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the switch belongs to (required)."),
				"switch_mac": prop("string", "The switch MAC address, e.g. A8-29-48-EE-EB-1D (required)."),
				"network_id": prop("string", "The id of the VLAN interface from omada_switch_networks_list (required)."),
				"vlan":       prop("integer", "The VLAN ID of that interface from omada_switch_networks_list, 1-4094 (required)."),
				"enable":     prop("boolean", "true turns the VLAN interface on, false turns it off (required)."),
			}, "site_id", "switch_mac", "network_id", "vlan", "enable")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID    string `json:"site_id"`
				SwitchMac string `json:"switch_mac"`
				NetworkID string `json:"network_id"`
				Vlan      int32  `json:"vlan"`
				Enable    *bool  `json:"enable"`
			}](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.SwitchMac == "":
				return nil, fmt.Errorf("switch_mac is required")
			case in.NetworkID == "":
				return nil, fmt.Errorf("network_id is required")
			case in.Vlan < 1 || in.Vlan > 4094:
				return nil, fmt.Errorf("vlan must be the VLAN ID of the interface (1-4094)")
			case in.Enable == nil:
				return nil, fmt.Errorf("enable is required (true or false)")
			}
			body := switchpkg.BatchApplyOswNetworkOpenApi{
				ApplyList: []switchpkg.OswNetworkBaseOpenApi{{Id: in.NetworkID, Vlan: in.Vlan, Status: in.Enable}},
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Switch().BatchApplySwitchNetwork(ctx, omadacID, in.SiteID, in.SwitchMac, body)
			})
		},
	}
}
