package metrics

import (
	pb "github.com/openconfig/gnmi/proto/gnmi"
)

// makePath builds a gNMI Path from a list of element names.
// Example: makePath("system","cpu","utilization") → /system/cpu/utilization
func makePath(elems ...string) *pb.Path {
	pathElems := make([]*pb.PathElem, len(elems))
	for i, e := range elems {
		pathElems[i] = &pb.PathElem{Name: e}
	}
	return &pb.Path{Elem: pathElems}
}

// makePathWithKey builds a gNMI Path where one element has a key.
// The arguments are: elem0, elem1, ..., elemWithKey, keyName, keyValue, leafElem
// Example: makePathWithKey("system","cpu","cores","id","0","utilization")
//
//	→ /system/cpu/cores[id=0]/utilization
func makePathWithKey(prefix1, prefix2, listElem, keyName, keyValue, leaf string) *pb.Path {
	return &pb.Path{
		Elem: []*pb.PathElem{
			{Name: prefix1},
			{Name: prefix2},
			{Name: listElem, Key: map[string]string{keyName: keyValue}},
			{Name: leaf},
		},
	}
}

func doubleVal(v float64) *pb.TypedValue {
	return &pb.TypedValue{Value: &pb.TypedValue_DoubleVal{DoubleVal: v}}
}

func uintVal(v uint64) *pb.TypedValue {
	return &pb.TypedValue{Value: &pb.TypedValue_UintVal{UintVal: v}}
}

func stringVal(v string) *pb.TypedValue {
	return &pb.TypedValue{Value: &pb.TypedValue_StringVal{StringVal: v}}
}
