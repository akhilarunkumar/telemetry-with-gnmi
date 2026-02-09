package metrics

import (
	"fmt"

	pb "github.com/openconfig/gnmi/proto/gnmi"
	"github.com/shirou/gopsutil/v3/net"
)

// CollectNetwork gathers per-interface I/O counters.
func CollectNetwork() ([]*pb.Update, error) {
	var updates []*pb.Update

	counters, err := net.IOCounters(true) // pernic=true for per-interface
	if err != nil {
		return nil, fmt.Errorf("network io counters: %w", err)
	}

	for _, c := range counters {
		iface := c.Name
		updates = append(updates,
			&pb.Update{
				Path: makePathWithKey("system", "network", "interfaces", "name", iface, "rx-bytes"),
				Val:  uintVal(c.BytesRecv),
			},
			&pb.Update{
				Path: makePathWithKey("system", "network", "interfaces", "name", iface, "tx-bytes"),
				Val:  uintVal(c.BytesSent),
			},
			&pb.Update{
				Path: makePathWithKey("system", "network", "interfaces", "name", iface, "rx-packets"),
				Val:  uintVal(c.PacketsRecv),
			},
			&pb.Update{
				Path: makePathWithKey("system", "network", "interfaces", "name", iface, "tx-packets"),
				Val:  uintVal(c.PacketsSent),
			},
			&pb.Update{
				Path: makePathWithKey("system", "network", "interfaces", "name", iface, "rx-errors"),
				Val:  uintVal(c.Errin),
			},
			&pb.Update{
				Path: makePathWithKey("system", "network", "interfaces", "name", iface, "tx-errors"),
				Val:  uintVal(c.Errout),
			},
		)
	}

	return updates, nil
}
