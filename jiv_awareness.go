package main

import (
	"fmt"
	"sort"
	"strings"
)

// jivInfrastructureContext exposes selected operational fields only.
// Never serialize Config, credentials, provider errors or raw logs.
func jivInfrastructureContext(c *Config) string {
	var b strings.Builder
	b.WriteString("\nIntegration accounts (last recorded status, not a live probe):")
	if len(c.Integrations) == 0 {
		b.WriteString(" none configured in Integration Centre.")
	}
	for _, a := range c.Integrations {
		if a == nil {
			continue
		}
		status := a.Status
		switch status {
		case "connected", "disconnected", "failed", "unsupported":
		default:
			status = "unknown"
		}
		fmt.Fprintf(&b, "\n- %q (%q): %s; checked %q", a.Nickname, a.Provider, status, a.Checked)
	}
	metricsMu.Lock()
	samples := make([]ServerMetrics, 0, len(lastMetrics))
	for _, m := range lastMetrics {
		samples = append(samples, m)
	}
	metricsMu.Unlock()
	sort.Slice(samples, func(i, j int) bool { return samples[i].Server < samples[j].Server })
	b.WriteString("\nMonitoring (cached samples only; not live probes):")
	if len(samples) == 0 {
		b.WriteString(" no measurements available.")
	}
	for _, m := range samples {
		if m.Error != "" {
			fmt.Fprintf(&b, "\n- %q: measurement failed; collected %q", m.Label, m.Collected)
			continue
		}
		fmt.Fprintf(&b, "\n- %q: collected %q; CPU %.1f%%; RAM %d/%d bytes; disk %d/%d bytes; swap %d/%d bytes; uptime %d seconds; network received/sent %d/%d bytes", m.Label, m.Collected, m.CPU, m.RAMUsed, m.RAMTotal, m.DiskUsed, m.DiskTotal, m.SwapUsed, m.SwapTotal, m.UptimeSec, m.NetRx, m.NetTx)
	}
	return b.String()
}
