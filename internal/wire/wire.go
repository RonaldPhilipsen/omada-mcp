// Package wire assembles the omada-mcp server from configuration and the
// Omada client: every curated group's tools registered through a shared
// tools.Base, the dispatch escape hatch only when enabled, into an
// mcpkit.Server gated by the config's read-only flag and group allowlist.
package wire

import (
	"github.com/RonaldPhilipsen/omada-mcp/internal/config"
	"github.com/RonaldPhilipsen/omada-mcp/internal/mcpkit"
	"github.com/RonaldPhilipsen/omada-mcp/internal/omadaclient"
	"github.com/RonaldPhilipsen/omada-mcp/internal/tools"
)

const ServerName = "omada"

func Build(cfg config.Config, omc *omadaclient.Client) (*mcpkit.Server, error) {
	b := &tools.Base{Omc: omc, Cfg: cfg}
	s := mcpkit.NewServer(ServerName, mcpkit.Options{
		ReadOnly:   cfg.ReadOnly,
		ToolGroups: cfg.ToolGroups,
	})

	all := []mcpkit.Tool{
		b.SiteList(), b.SiteGet(), b.SiteCreate(), b.SiteDelete(),
		b.ClientList(), b.ClientGet(), b.ClientBlock(), b.ClientUnblock(), b.ClientReconnect(),
		b.DeviceList(), b.DevicesBySite(), b.DeviceReboot(), b.TopologyGet(),
		b.DeviceAccessMgmtGet(), b.DeviceAccessMgmtModify(), b.SSHSettingGet(), b.SSHSettingModify(),
		b.LanNetworksList(), b.LanNetworkGet(), b.LanNetworkCreate(), b.LanNetworkModify(), b.LanNetworkDelete(), b.DhcpList(),
		b.VpnList(), b.VpnS2sList(), b.VpnC2sServersList(), b.VpnS2sModify(),
		b.InsightOverview(), b.InsightUnresolvedCount(), b.InsightIncidents(),
		b.LogAlerts(), b.LogEvents(),
		b.ApRadioConfigGet(), b.ApRadioConfigModify(), b.ApRadiosGet(), b.ApAvailableChannelGet(),
		b.ApPortsList(), b.ApPortModify(), b.ApPortVlansList(),
		b.ApVlanGet(), b.ApVlanModify(), b.ApIPSettingGet(), b.ApIPSettingModify(),
		b.WirelessWlansList(), b.WirelessSsidsList(), b.WirelessSsidGet(), b.WirelessSsidBandSteerModify(),
		b.AclGatewayList(), b.AclGatewayCreate(), b.AclGatewayModify(),
		b.AclApList(), b.AclApCreate(), b.AclApModify(),
		b.AclSwitchList(), b.AclSwitchCreate(), b.AclSwitchModify(),
		b.AclDelete(), b.AclModifyIndex(),
		b.MacFilterAllowList(), b.MacFilterDenyList(), b.MacFilterAdd(), b.MacFilterRemove(),
		b.SsidMacFilterModify(),
		b.GroupProfileList(), b.GroupProfileCreate(), b.GroupProfileModify(), b.GroupProfileDelete(),
		b.PortForwardList(), b.PortForwardCreate(), b.PortForwardModify(), b.PortForwardDelete(),
		b.UpnpSettingGet(), b.UpnpSettingModify(),
		b.AttackDefenseSettingGet(), b.AttackDefenseSettingModify(),
		b.SwitchPortsOverview(), b.SwitchPortModify(), b.SwitchPortEnable(),
		b.LanProfilesList(), b.LanProfileCreate(), b.LanProfileModify(), b.LanProfileDelete(),
		b.SwitchNetworksList(), b.SwitchNetworkModify(),
		b.SwitchPortNetworksList(), b.SwitchNetworkEnable(),
		b.ClientIpSettingModify(),
		b.BonjourServiceList(), b.BonjourServiceCreate(), b.BonjourServiceModify(), b.BonjourServiceDelete(),
		b.BonjourRuleList(), b.BonjourRuleCreate(), b.BonjourRuleModify(), b.BonjourRuleDelete(),
	}
	for _, tl := range all {
		s.Register(tl)
	}

	if cfg.EnableDispatch {
		s.Register(b.OpsLookup())
		s.Register(b.OpsCall())
	}

	return s, nil
}
