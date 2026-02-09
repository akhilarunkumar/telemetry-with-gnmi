package metrics

import (
	"fmt"

	pb "github.com/openconfig/gnmi/proto/gnmi"
	"github.com/shirou/gopsutil/v3/mem"
)

// CollectMemory gathers virtual and swap memory statistics.
func CollectMemory() ([]*pb.Update, error) {
	var updates []*pb.Update

	vm, err := mem.VirtualMemory()
	if err != nil {
		return nil, fmt.Errorf("virtual memory: %w", err)
	}

	updates = append(updates,
		&pb.Update{
			Path: makePath("system", "memory", "total"),
			Val:  uintVal(vm.Total),
		},
		&pb.Update{
			Path: makePath("system", "memory", "used"),
			Val:  uintVal(vm.Used),
		},
		&pb.Update{
			Path: makePath("system", "memory", "available"),
			Val:  uintVal(vm.Available),
		},
		&pb.Update{
			Path: makePath("system", "memory", "used-percent"),
			Val:  doubleVal(vm.UsedPercent),
		},
	)

	sw, err := mem.SwapMemory()
	if err == nil && sw != nil {
		updates = append(updates,
			&pb.Update{
				Path: makePath("system", "memory", "swap-total"),
				Val:  uintVal(sw.Total),
			},
			&pb.Update{
				Path: makePath("system", "memory", "swap-used"),
				Val:  uintVal(sw.Used),
			},
		)
	}

	return updates, nil
}
