package server

import (
	pb "github.com/openconfig/gnmi/proto/gnmi"
)

// pathString converts a gNMI Path to a slash-separated string for logging.
func pathString(p *pb.Path) string {
	if p == nil {
		return "/"
	}
	s := ""
	for _, e := range p.GetElem() {
		s += "/" + e.GetName()
		for k, v := range e.GetKey() {
			s += "[" + k + "=" + v + "]"
		}
	}
	if s == "" {
		return "/"
	}
	return s
}

// pathMatches reports whether update's path matches the subscription path.
// A subscription path is a prefix: subscribing to /system/cpu matches
// /system/cpu/utilization, /system/cpu/cores[id=0]/utilization, etc.
// An empty or root subscription path matches everything.
func pathMatches(subscPath, updatePath *pb.Path) bool {
	subElems := subscPath.GetElem()
	updElems := updatePath.GetElem()

	// Empty subscription = wildcard, matches all.
	if len(subElems) == 0 {
		return true
	}

	// Subscription path longer than update path can never match.
	if len(subElems) > len(updElems) {
		return false
	}

	for i, se := range subElems {
		ue := updElems[i]
		if se.GetName() != ue.GetName() {
			return false
		}
		// If the subscription elem specifies keys, they must all match.
		for k, v := range se.GetKey() {
			if ue.GetKey()[k] != v {
				return false
			}
		}
	}
	return true
}

// filterUpdates returns only updates whose paths match at least one of the
// subscription paths. If subsPaths is empty, all updates are returned.
func filterUpdates(updates []*pb.Update, subsPaths []*pb.Path) []*pb.Update {
	if len(subsPaths) == 0 {
		return updates
	}

	var out []*pb.Update
	for _, u := range updates {
		for _, sp := range subsPaths {
			if pathMatches(sp, u.Path) {
				out = append(out, u)
				break
			}
		}
	}
	return out
}
