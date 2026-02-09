package metrics

import (
	"fmt"
	"strconv"

	pb "github.com/openconfig/gnmi/proto/gnmi"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/load"
)

// CollectCPU gathers CPU utilization, per-core stats, and load averages.
func CollectCPU() ([]*pb.Update, error) {
	var updates []*pb.Update

	// Overall CPU utilization (averaged across all cores).
	pcts, err := cpu.Percent(0, false)
	if err != nil {
		return nil, fmt.Errorf("cpu percent: %w", err)
	}
	if len(pcts) > 0 {
		updates = append(updates, &pb.Update{
			Path: makePath("system", "cpu", "utilization"),
			Val:  doubleVal(pcts[0]),
		})
	}

	// Per-core utilization.
	perCore, err := cpu.Percent(0, true)
	if err != nil {
		return nil, fmt.Errorf("cpu per-core percent: %w", err)
	}
	for i, pct := range perCore {
		updates = append(updates, &pb.Update{
			Path: makePathWithKey("system", "cpu", "cores", "id", strconv.Itoa(i), "utilization"),
			Val:  doubleVal(pct),
		})
	}

	// Load averages.
	avg, err := load.Avg()
	if err == nil && avg != nil {
		updates = append(updates,
			&pb.Update{
				Path: makePath("system", "cpu", "load-avg-1"),
				Val:  doubleVal(avg.Load1),
			},
			&pb.Update{
				Path: makePath("system", "cpu", "load-avg-5"),
				Val:  doubleVal(avg.Load5),
			},
			&pb.Update{
				Path: makePath("system", "cpu", "load-avg-15"),
				Val:  doubleVal(avg.Load15),
			},
		)
	}

	return updates, nil
}
