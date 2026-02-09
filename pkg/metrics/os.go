package metrics

import (
	"fmt"

	pb "github.com/openconfig/gnmi/proto/gnmi"
	"github.com/shirou/gopsutil/v3/host"
)

// CollectOS gathers OS-level information: uptime, hostname, version, kernel.
func CollectOS() ([]*pb.Update, error) {
	var updates []*pb.Update

	uptime, err := host.Uptime()
	if err != nil {
		return nil, fmt.Errorf("uptime: %w", err)
	}
	updates = append(updates, &pb.Update{
		Path: makePath("system", "os", "uptime"),
		Val:  uintVal(uptime),
	})

	info, err := host.Info()
	if err != nil {
		return nil, fmt.Errorf("host info: %w", err)
	}

	updates = append(updates,
		&pb.Update{
			Path: makePath("system", "os", "hostname"),
			Val:  stringVal(info.Hostname),
		},
		&pb.Update{
			Path: makePath("system", "os", "version"),
			Val:  stringVal(info.PlatformVersion),
		},
		&pb.Update{
			Path: makePath("system", "os", "kernel-version"),
			Val:  stringVal(info.KernelVersion),
		},
		&pb.Update{
			Path: makePath("system", "os", "platform"),
			Val:  stringVal(info.Platform),
		},
	)

	return updates, nil
}
