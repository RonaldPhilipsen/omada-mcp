package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/RonaldPhilipsen/omada/cloud/device"
	"github.com/RonaldPhilipsen/omada/cloud/gateway"
	"github.com/RonaldPhilipsen/omada/cloud/remote"

	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
	"github.com/RonaldPhilipsen/omada-mcp/internal/omadaclient"
)

// deviceListIn's page defaults to 1 and page_size to 20.
type deviceListIn struct {
	OmacIDArg
	SiteID   string `json:"site_id"`
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"page_size,omitempty"`
}

// DeviceList returns the omada_device_list tool. page defaults to 1 and
// page_size to 20.
func (b *Base) DeviceList() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_device_list",
		Description: "List devices in an Omada site with paging. page starts at 1 (default 1); page_size is the number of entries per page (default 20).",
		Group:       "device",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID to list devices for (required)."),
				"page":      prop("integer", "Page number, starting at 1 (default 1)."),
				"page_size": prop("integer", "Entries per page (default 20)."),
			}, "site_id")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[deviceListIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			if in.Page == 0 {
				in.Page = 1
			}
			if in.PageSize == 0 {
				in.PageSize = 20
			}
			omadacID, err := b.ResolveOmac(in.OmacIDArg)
			if err != nil {
				return nil, err
			}
			resp, err := b.Omc.CloudAPI().Devices().GetDeviceList(ctx, omadacID, in.SiteID, &device.GetDeviceListParams{
				Page:     int32(in.Page),
				PageSize: int32(in.PageSize),
			})
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			var result json.RawMessage
			if err := omadaclient.Envelope(resp, &result); err != nil {
				return nil, err
			}
			return mcpkit.JSONResult(resultPayload(result))
		},
	}
}

type siteOnlyIn struct {
	OmacIDArg
	SiteID string `json:"site_id"`
}

func siteOnlySchema() map[string]any {
	return objectSchema(map[string]any{
		"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
		"site_id":   prop("string", "The site ID (required)."),
	}, "site_id")
}

// DevicesBySite returns the omada_devices_by_site tool: every device in a
// site, without paging.
func (b *Base) DevicesBySite() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_devices_by_site",
		Description: "List every device in an Omada site, without paging.",
		Group:       "device",
		Register: func(t *mcp.Tool) {
			t.InputSchema = siteOnlySchema()
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[siteOnlyIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			omadacID, err := b.ResolveOmac(in.OmacIDArg)
			if err != nil {
				return nil, err
			}
			resp, err := b.Omc.CloudAPI().Devices().GetAllDeviceBySite(ctx, omadacID, in.SiteID)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			var result json.RawMessage
			if err := omadaclient.Envelope(resp, &result); err != nil {
				return nil, err
			}
			return mcpkit.JSONResult(resultPayload(result))
		},
	}
}

type deviceRebootIn struct {
	OmacIDArg
	SiteID    string `json:"site_id"`
	DeviceMac string `json:"device_mac"`
}

func (b *Base) DeviceReboot() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_device_reboot",
		Description: "Reboot an Omada device by site and device MAC address.",
		Group:       "device",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":  prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":    prop("string", "The site ID the device belongs to (required)."),
				"device_mac": prop("string", "The device MAC address to reboot (required)."),
			}, "site_id", "device_mac")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[deviceRebootIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			if in.DeviceMac == "" {
				return nil, fmt.Errorf("device_mac is required")
			}
			omadacID, err := b.ResolveOmac(in.OmacIDArg)
			if err != nil {
				return nil, err
			}
			resp, err := b.Omc.CloudAPI().Devices().RebootDevice(ctx, omadacID, in.SiteID, in.DeviceMac)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			var result json.RawMessage
			if err := omadaclient.Envelope(resp, &result); err != nil {
				return nil, err
			}
			return mcpkit.JSONResult(resultPayload(result))
		},
	}
}

func (b *Base) TopologyGet() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_topology_get",
		Description: "Get an Omada site's network topology.",
		Group:       "device",
		Register: func(t *mcp.Tool) {
			t.InputSchema = siteOnlySchema()
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[siteOnlyIn](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			omadacID, err := b.ResolveOmac(in.OmacIDArg)
			if err != nil {
				return nil, err
			}
			resp, err := b.Omc.CloudAPI().Topology().GetTopology(ctx, omadacID, in.SiteID)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()
			var result json.RawMessage
			if err := omadaclient.Envelope(resp, &result); err != nil {
				return nil, err
			}
			return mcpkit.JSONResult(resultPayload(result))
		},
	}
}

// requireBodyKeys fails when the raw body lacks one of keys. It guards
// body types whose bool fields have no omitempty: a missing key would be
// sent as false.
func requireBodyKeys(args *mcpkit.Args, hint string, keys ...string) error {
	var raw struct {
		Body map[string]json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(*args, &raw); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	for _, k := range keys {
		if _, ok := raw.Body[k]; !ok {
			return fmt.Errorf("body.%s is required: a missing value would be sent as false; %s", k, hint)
		}
	}
	return nil
}

// deviceAccessMgmtBodyDesc documents device.DeviceAccessManagementSetting.
const deviceAccessMgmtBodyDesc = "body mirrors the Omada request type device.DeviceAccessManagementSetting: webControlHttp, webControlHttps and appDiscovery (all three required; the body type sends a missing one as false). " +
	"appDiscovery true needs webControlHttps true. Get first with omada_device_access_mgmt_get and change only the needed field. " +
	"This setting is controller-wide: it turns the local web UI of all adopted devices on or off. It does not choose which networks may reach a device; " +
	"for that, use the management VLAN tools (omada_switch_network_modify, omada_ap_vlan_modify) and gateway ACLs (omada_acl_gateway_create). " +
	"Turning web access off does not cut the controller's own management link."

// DeviceAccessMgmtGet returns the omada_device_access_mgmt_get tool: the
// controller-wide device web access setting (GET /device-mgmt).
func (b *Base) DeviceAccessMgmtGet() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_device_access_mgmt_get",
		Description: "Get the controller-wide device access management setting (Omada operation GetDeviceAccessMgmtSetting): webControlHttp and webControlHttps (local web UI of adopted devices over HTTP and HTTPS) and appDiscovery. " +
			"It applies to all adopted devices, the gateway included; it is not per network.",
		Group: "device",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
			})
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[OmacIDArg](args)
			if err != nil {
				return nil, err
			}
			return securityCall(b, *in, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Devices().GetDeviceAccessMgmtSetting(ctx, omadacID)
			})
		},
	}
}

// DeviceAccessMgmtModify returns the omada_device_access_mgmt_modify tool:
// PATCH the controller-wide device web access setting.
func (b *Base) DeviceAccessMgmtModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name:        "omada_device_access_mgmt_modify",
		Description: "Modify the controller-wide device access management setting (Omada operation ModifyDeviceAccessMgmtSetting, PATCH). " + deviceAccessMgmtBodyDesc,
		Group:       "device",
		Mutating:    true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"body":      prop("object", "Access setting; mirrors the Omada request type device.DeviceAccessManagementSetting. "+deviceAccessMgmtBodyDesc),
			}, "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				Body device.DeviceAccessManagementSetting `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			if err := requireBodyKeys(args, "start from omada_device_access_mgmt_get", "webControlHttp", "webControlHttps", "appDiscovery"); err != nil {
				return nil, err
			}
			if in.Body.AppDiscovery && !in.Body.WebControlHttps {
				return nil, fmt.Errorf("body.appDiscovery true needs body.webControlHttps true")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Devices().ModifyDeviceAccessMgmtSetting(ctx, omadacID, in.Body)
			})
		},
	}
}

// sshSettingBodyDesc documents remote.SSHSetting (the gateway endpoint uses
// the same schema).
const sshSettingBodyDesc = "body mirrors the Omada request type SSHSetting: sshEnable (required; the body type sends a missing value as false), " +
	"sshServerPort (22 or 1025-65535) and layer3Access (the spec says only \"whether to enable layer 3 accessibility\"; it is understood to allow SSH to devices from other subnets, through the gateway). " +
	"Get first with omada_ssh_setting_get and change only the needed field. The OpenAPI has no setting that limits SSH or the web UI of the gateway to chosen networks; " +
	"to block a network from the gateway, use a gateway ACL (omada_acl_gateway_create)."

// SSHSettingGet returns the omada_ssh_setting_get tool: the site's device
// SSH setting (GET /sites/{siteId}/ssh).
func (b *Base) SSHSettingGet() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_ssh_setting_get",
		Description: "Get the site-wide SSH setting of the adopted devices (Omada operation GetSshSetting): sshEnable, sshServerPort and layer3Access. " +
			"The OpenAPI has no read of a per-gateway SSH override; omada_ssh_setting_modify can write one.",
		Group: "device",
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id": prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":   prop("string", "The site ID (required)."),
			}, "site_id")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID string `json:"site_id"`
			}](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				return b.Omc.CloudAPI().Remote().GetSshSetting(ctx, omadacID, in.SiteID)
			})
		},
	}
}

// SSHSettingModify returns the omada_ssh_setting_modify tool: PUT the
// site-wide SSH setting, or with gateway_mac the SSH setting of one gateway.
func (b *Base) SSHSettingModify() mcpkit.Tool {
	return mcpkit.Tool{
		Name: "omada_ssh_setting_modify",
		Description: "Modify the SSH setting of the adopted devices (PUT). Without gateway_mac it changes the site-wide setting (Omada operation UpdateSshSetting); " +
			"with gateway_mac it changes the setting of that gateway only (Omada operation ModifySshSettingByMac). " + sshSettingBodyDesc,
		Group:    "device",
		Mutating: true,
		Register: func(t *mcp.Tool) {
			t.InputSchema = objectSchema(map[string]any{
				"omadac_id":   prop("string", "Omada controller ID; defaults to the configured OMADA_OMADAC_ID."),
				"site_id":     prop("string", "The site ID (required)."),
				"gateway_mac": prop("string", "Optional gateway MAC address, e.g. 50-3D-D1-00-00-01. Set it to change only that gateway; leave it out for the site-wide setting."),
				"body":        prop("object", "SSH setting; mirrors the Omada request type SSHSetting. "+sshSettingBodyDesc),
			}, "site_id", "body")
		},
		Handler: func(ctx context.Context, args *mcpkit.Args) (*mcp.CallToolResult, error) {
			in, err := mcpkit.OnArgs[struct {
				OmacIDArg
				SiteID     string            `json:"site_id"`
				GatewayMac string            `json:"gateway_mac,omitempty"`
				Body       remote.SSHSetting `json:"body"`
			}](args)
			if err != nil {
				return nil, err
			}
			if in.SiteID == "" {
				return nil, fmt.Errorf("site_id is required")
			}
			if err := requireBodyKeys(args, "start from omada_ssh_setting_get", "sshEnable"); err != nil {
				return nil, err
			}
			if p := in.Body.SshServerPort; p != nil && *p != 22 && (*p < 1025 || *p > 65535) {
				return nil, fmt.Errorf("body.sshServerPort must be 22 or 1025-65535")
			}
			return securityCall(b, in.OmacIDArg, func(omadacID string) (*http.Response, error) {
				if in.GatewayMac != "" {
					return b.Omc.CloudAPI().Gateway().ModifySshSettingByMac(ctx, omadacID, in.SiteID, in.GatewayMac, gateway.SSHSetting{
						SshEnable:     in.Body.SshEnable,
						SshServerPort: in.Body.SshServerPort,
						Layer3Access:  in.Body.Layer3Access,
					})
				}
				return b.Omc.CloudAPI().Remote().UpdateSshSetting(ctx, omadacID, in.SiteID, in.Body)
			})
		},
	}
}
