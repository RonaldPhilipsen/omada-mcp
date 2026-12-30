package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RonaldPhilipsen/omada/cloud/lan"
	"github.com/RonaldPhilipsen/omada/cloud/remote"
	"github.com/RonaldPhilipsen/omada/cloud/security"

	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
)

// gatewayBody decodes a request body into T and refuses it when a field that
// the controller needs is not there. Without this check, a missing field goes
// out as 0 or false. It also returns the raw fields for more checks.
func gatewayBody[T any](raw json.RawMessage, required ...string) (T, map[string]json.RawMessage, error) {
	var body T
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return body, nil, fmt.Errorf("body is required and must be an object")
	}
	if err := requireFields(fields, required...); err != nil {
		return body, nil, err
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return body, nil, fmt.Errorf("body: %w", err)
	}
	return body, fields, nil
}

func requireFields(fields map[string]json.RawMessage, names ...string) error {
	for _, name := range names {
		if v, ok := fields[name]; !ok || string(v) == "null" || string(v) == `""` {
			return fmt.Errorf("body.%s is required", name)
		}
	}
	return nil
}

type gatewaySiteIn struct {
	OmacIDArg
	SiteID string `json:"site_id"`
}

type gatewayBodyIn struct {
	gatewaySiteIn
	Body json.RawMessage `json:"body"`
}

type portForwardIn struct {
	gatewayBodyIn
	PortForwardingID string `json:"port_forwarding_id"`
}

// gatewayGet builds a read tool whose only input is the site.
func (b *Base) gatewayGet(name, description string, call func(ctx context.Context, omadacID, siteID string) (*http.Response, error)) mcpkit.Tool {
	return mcpkit.Tool{
		Name:        name,
		Description: description,
		Group:       "security",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to read (required)."),
			}, "site_id")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[gatewaySiteIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return call(ctx, omadacID, in.SiteID)
			})
		},
	}
}

// PortForwardList returns the omada_port_forward_list tool.
func (b *Base) PortForwardList() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_port_forward_list",
		Description: "List the port forwarding rules of the site's gateway with paging. Each rule has its ID, name, status, dMZ, from (0=any source, 1=limited addresses), externalPort, forwardIp, forwardPort and protocol (0=all, 1=TCP, 2=UDP).",
		Group:       "security",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to list port forwarding rules for (required)."),
				"page":      prop("integer", "Page number, starting at 1 (default 1)."),
				"page_size": prop("integer", "Entries per page, 1 to 1000 (default 20)."),
			}, "site_id")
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
				return b.Omc.CloudAPI().Lan().GetPortForwardingList(ctx, omadacID, in.SiteID, &lan.GetPortForwardingListParams{
					Page: int32(page), PageSize: int32(pageSize),
				})
			})
		},
	}
}

// portForwardBodyDesc documents the PortForwardingConfig fields.
const portForwardBodyDesc = "body mirrors the Omada request type lan.PortForwardingConfig. " +
	"Always required: name (1 to 64 characters), status (true=enabled), dMZ (true opens all ports and forwards all external traffic to forwardIp), from (source: 0=any, 1=limited addresses) and forwardIp (the LAN destination). " +
	"Required when dMZ is false: externalPort (1 to 65535), forwardPort (one port or a range such as 1-10) and protocol (0=all, 1=TCP, 2=UDP). The ports are strings. " +
	"Required when from is 1: limitedAddresses, a list of strings; the library does not say which address format it uses. " +
	"Optional: interfaceWanPortId (list of WAN port IDs), wanIps (list of {wanId, ip}) and virtualWanId (list of virtual WAN IDs). The library does not say if the controller needs one of them, so copy them from a similar rule in omada_port_forward_list. "

func portForwardBody(raw json.RawMessage) (lan.PortForwardingConfig, error) {
	body, fields, err := gatewayBody[lan.PortForwardingConfig](raw, "name", "status", "dMZ", "from", "forwardIp")
	if err != nil {
		return body, err
	}
	if !body.DMZ {
		if err := requireFields(fields, "externalPort", "forwardPort", "protocol"); err != nil {
			return body, err
		}
	}
	if body.From == 1 {
		if err := requireFields(fields, "limitedAddresses"); err != nil {
			return body, err
		}
	}
	return body, nil
}

// PortForwardCreate returns the omada_port_forward_create tool.
func (b *Base) PortForwardCreate() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_port_forward_create",
		Description: "Create a port forwarding rule on the site's gateway. An enabled rule makes a LAN host reachable from the internet. " + portForwardBodyDesc,
		Group:       "security",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to create the rule in (required)."),
				"body":      prop("object", "Rule; mirrors the Omada request type lan.PortForwardingConfig."),
			}, "site_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[gatewayBodyIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			body, err := portForwardBody(in.Body)
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().CreatePortForwarding(ctx, omadacID, in.SiteID, body)
			})
		},
	}
}

// PortForwardModify returns the omada_port_forward_modify tool.
func (b *Base) PortForwardModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_port_forward_modify",
		Description: "Replace a port forwarding rule; include the full rule, not just the changed fields, because the request is a PUT. " + portForwardBodyDesc,
		Group:       "security",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":          prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":            prop("string", "The site ID the rule belongs to (required)."),
				"port_forwarding_id": prop("string", "The rule ID, from omada_port_forward_list (required)."),
				"body":               prop("object", "Rule; mirrors the Omada request type lan.PortForwardingConfig."),
			}, "site_id", "port_forwarding_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[portForwardIn](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.PortForwardingID == "":
				return nil, fmt.Errorf("port_forwarding_id is required")
			}
			body, err := portForwardBody(in.Body)
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().ModifyPortForwarding(ctx, omadacID, in.SiteID, in.PortForwardingID, body)
			})
		},
	}
}

// PortForwardDelete returns the omada_port_forward_delete tool.
func (b *Base) PortForwardDelete() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_port_forward_delete",
		Description: "Delete a port forwarding rule. The service behind it is then no longer reachable through this rule.",
		Group:       "security",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":          prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":            prop("string", "The site ID the rule belongs to (required)."),
				"port_forwarding_id": prop("string", "The rule ID, from omada_port_forward_list (required)."),
			}, "site_id", "port_forwarding_id")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[portForwardIn](args)
			if err != nil {
				return nil, err
			}
			switch {
			case in.SiteID == "":
				return nil, fmt.Errorf("site_id is required")
			case in.PortForwardingID == "":
				return nil, fmt.Errorf("port_forwarding_id is required")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Lan().DeletePortForwarding(ctx, omadacID, in.SiteID, in.PortForwardingID)
			})
		},
	}
}

// UpnpSettingGet returns the omada_upnp_setting_get tool.
func (b *Base) UpnpSettingGet() mcpkit.Tool {
	return b.gatewayGet("omada_upnp_setting_get",
		"Get the UPnP setting of the site's gateway: enable, networkIds (LAN networks) and wanPortIds (WAN ports).",
		func(ctx context.Context, omadacID, siteID string) (*http.Response, error) {
			return b.Omc.CloudAPI().Remote().GetUpnpSetting(ctx, omadacID, siteID)
		})
}

// UpnpSettingModify returns the omada_upnp_setting_modify tool.
func (b *Base) UpnpSettingModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_upnp_setting_modify",
		Description: "Replace the UPnP setting of the site's gateway; include the full setting, because the request is a PUT. " +
			"body mirrors the Omada request type remote.UpnpSettingOpenApiVO. enable is required. " +
			"networkIds (LAN network IDs from omada_lan_networks_list) and wanPortIds (WAN port IDs): copy them from omada_upnp_setting_get. The library does not say if the controller needs them.",
		Group:    "security",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to change (required)."),
				"body":      prop("object", "Setting; mirrors the Omada request type remote.UpnpSettingOpenApiVO."),
			}, "site_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[gatewayBodyIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			body, _, err := gatewayBody[remote.UpnpSettingOpenApiVO](in.Body, "enable")
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Remote().UpdateUpnpSetting(ctx, omadacID, in.SiteID, body)
			})
		},
	}
}

// AttackDefenseSettingGet returns the omada_attack_defense_setting_get tool.
func (b *Base) AttackDefenseSettingGet() mcpkit.Tool {
	return b.gatewayGet("omada_attack_defense_setting_get",
		"Get the attack defense setting of the site's gateway firewall: flood protection with its limits, and the packet checks such as block ping from WAN.",
		func(ctx context.Context, omadacID, siteID string) (*http.Response, error) {
			return b.Omc.CloudAPI().Security().GetAttackDefenseSetting(ctx, omadacID, siteID)
		})
}

// attackDefenseRequired are the switches that the request always sends.
var attackDefenseRequired = []string{
	"tcpConnEnable", "udpConnEnable", "icmpConnEnable",
	"tcpSrcEnable", "udpSrcEnable", "icmpSrcEnable",
	"tcpScanEnable", "pingDeathEnable", "largePingEnable", "pingWanEnable",
	"winNukeAttackEnable", "tcpFinNoAckEnable", "tcpSynFinEnable", "specifiedOptionEnable",
}

// AttackDefenseSettingModify returns the omada_attack_defense_setting_modify
// tool.
func (b *Base) AttackDefenseSettingModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_attack_defense_setting_modify",
		Description: "Modify the attack defense setting of the site's gateway firewall. Include every switch, not just the changed one, because a missing switch would turn that protection off. " +
			"body mirrors the Omada request type security.AttackDefenseSetting. Required booleans: " +
			"tcpConnEnable, udpConnEnable, icmpConnEnable (multi-connection floods), tcpSrcEnable, udpSrcEnable, icmpSrcEnable (stationary source floods), tcpScanEnable, pingDeathEnable, largePingEnable, pingWanEnable, winNukeAttackEnable, tcpFinNoAckEnable, tcpSynFinEnable and specifiedOptionEnable. " +
			"Optional: tcpConnLimit, udpConnLimit, icmpConnLimit, tcpSrcLimit, udpSrcLimit, icmpSrcLimit (100 to 99999), largePingThreshold (28 to 65535), tcpScanReject, icmpTimestampRequestReject and specifiedOption (noOperationEnable, recordRouteEnable, securityOptionEnable, streamEnable, timestampEnable). " +
			"The library does not say what happens to an optional field that is left out, so copy all values from omada_attack_defense_setting_get and then change what you need.",
		Group:    "security",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to change (required)."),
				"body":      prop("object", "Setting; mirrors the Omada request type security.AttackDefenseSetting."),
			}, "site_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[gatewayBodyIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			body, _, err := gatewayBody[security.AttackDefenseSetting](in.Body, attackDefenseRequired...)
			if err != nil {
				return nil, err
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Security().ModifyAttackDefenseSetting(ctx, omadacID, in.SiteID, body)
			})
		},
	}
}
