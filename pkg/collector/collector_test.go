package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	"github.com/akhilarunkumar/gnmi-telemetry/pkg/metrics"
	pb "github.com/openconfig/gnmi/proto/gnmi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// --- Path parsing tests ---

func TestParsePath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"/system/cpu/utilization", "/system/cpu/utilization"},
		{"system/cpu", "/system/cpu"},
		{"/", "/"},
		{"", "/"},
	}
	for _, tt := range tests {
		p := parsePath(tt.input)
		got := pathToString(p)
		if got != tt.want {
			t.Errorf("parsePath(%q) = %s, want %s", tt.input, got, tt.want)
		}
	}
}

func TestParsePathWithKeys(t *testing.T) {
	p := parsePath("/system/network/interfaces[name=en0]/rx-bytes")
	elems := p.GetElem()
	if len(elems) != 4 {
		t.Fatalf("expected 4 elems, got %d", len(elems))
	}
	if elems[2].GetName() != "interfaces" {
		t.Errorf("elem[2] name: got %s, want interfaces", elems[2].GetName())
	}
	if elems[2].GetKey()["name"] != "en0" {
		t.Errorf("elem[2] key[name]: got %s, want en0", elems[2].GetKey()["name"])
	}
	if elems[3].GetName() != "rx-bytes" {
		t.Errorf("elem[3] name: got %s, want rx-bytes", elems[3].GetName())
	}
}

func TestSplitPath(t *testing.T) {
	parts := splitPath("system/network/interfaces[name=en0]/rx-bytes")
	want := []string{"system", "network", "interfaces[name=en0]", "rx-bytes"}
	if len(parts) != len(want) {
		t.Fatalf("got %v, want %v", parts, want)
	}
	for i := range want {
		if parts[i] != want[i] {
			t.Errorf("part[%d]: got %s, want %s", i, parts[i], want[i])
		}
	}
}

// --- Output handler tests ---

func TestTypedValueToInterface(t *testing.T) {
	tests := []struct {
		name string
		tv   *pb.TypedValue
		want interface{}
	}{
		{"double", &pb.TypedValue{Value: &pb.TypedValue_DoubleVal{DoubleVal: 3.14}}, 3.14},
		{"uint", &pb.TypedValue{Value: &pb.TypedValue_UintVal{UintVal: 42}}, uint64(42)},
		{"string", &pb.TypedValue{Value: &pb.TypedValue_StringVal{StringVal: "hello"}}, "hello"},
		{"bool", &pb.TypedValue{Value: &pb.TypedValue_BoolVal{BoolVal: true}}, true},
		{"nil", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := typedValueToInterface(tt.tv)
			if got != tt.want {
				t.Errorf("typedValueToInterface = %v (%T), want %v (%T)", got, got, tt.want, tt.want)
			}
		})
	}
}

func TestNotificationToEntries(t *testing.T) {
	notif := &pb.Notification{
		Timestamp: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).UnixNano(),
		Update: []*pb.Update{
			{
				Path: &pb.Path{Elem: []*pb.PathElem{{Name: "system"}, {Name: "cpu"}, {Name: "utilization"}}},
				Val:  &pb.TypedValue{Value: &pb.TypedValue_DoubleVal{DoubleVal: 55.5}},
			},
			{
				Path: &pb.Path{Elem: []*pb.PathElem{{Name: "system"}, {Name: "memory"}, {Name: "used"}}},
				Val:  &pb.TypedValue{Value: &pb.TypedValue_UintVal{UintVal: 8192}},
			},
		},
	}

	entries := notificationToEntries(notif)
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}
	if entries[0].Path != "/system/cpu/utilization" {
		t.Errorf("entry[0] path: %s", entries[0].Path)
	}
	if entries[0].Value != 55.5 {
		t.Errorf("entry[0] value: %v", entries[0].Value)
	}
	if entries[1].Value != uint64(8192) {
		t.Errorf("entry[1] value: %v", entries[1].Value)
	}
	if entries[0].Timestamp == "" {
		t.Error("expected non-empty timestamp")
	}
}

func TestFileHandler(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test-output.jsonl")

	fh, err := NewFileHandler(path)
	if err != nil {
		t.Fatalf("NewFileHandler: %v", err)
	}

	resp := &pb.SubscribeResponse{
		Response: &pb.SubscribeResponse_Update{
			Update: &pb.Notification{
				Timestamp: time.Now().UnixNano(),
				Update: []*pb.Update{
					{
						Path: &pb.Path{Elem: []*pb.PathElem{{Name: "system"}, {Name: "os"}, {Name: "uptime"}}},
						Val:  &pb.TypedValue{Value: &pb.TypedValue_UintVal{UintVal: 12345}},
					},
				},
			},
		},
	}

	if err := fh.Handle(resp); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if err := fh.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	var entry MetricEntry
	if err := json.Unmarshal(bytes.TrimSpace(data), &entry); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if entry.Path != "/system/os/uptime" {
		t.Errorf("path: %s", entry.Path)
	}
}

func TestStdoutHandlerSyncResponseIgnored(t *testing.T) {
	h := NewStdoutHandler()
	// sync_response should not produce output or error.
	resp := &pb.SubscribeResponse{
		Response: &pb.SubscribeResponse_SyncResponse{SyncResponse: true},
	}
	if err := h.Handle(resp); err != nil {
		t.Errorf("Handle sync_response: %v", err)
	}
}

// --- Build subscribe request test ---

func TestBuildSubscribeRequest(t *testing.T) {
	cfg := config.DefaultCollectorConfig()
	c := New(cfg, NewStdoutHandler())

	req := c.buildSubscribeRequest()
	sub := req.GetSubscribe()
	if sub == nil {
		t.Fatal("expected SubscriptionList")
	}
	if sub.Mode != pb.SubscriptionList_STREAM {
		t.Errorf("mode: got %s, want STREAM", sub.Mode)
	}
	if len(sub.Subscription) != len(cfg.Collector.Subscriptions) {
		t.Errorf("subscriptions: got %d, want %d", len(sub.Subscription), len(cfg.Collector.Subscriptions))
	}
}

// --- NewOutputHandler routing test ---

func TestNewOutputHandlerStdout(t *testing.T) {
	h, err := NewOutputHandler(os.Stdout, "json", "")
	if err != nil {
		t.Fatalf("NewOutputHandler: %v", err)
	}
	if _, ok := h.(*StdoutHandler); !ok {
		t.Errorf("expected *StdoutHandler, got %T", h)
	}
	h.Close()
}

func TestNewOutputHandlerFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.jsonl")
	h, err := NewOutputHandler(nil, "json", path)
	if err != nil {
		t.Fatalf("NewOutputHandler: %v", err)
	}
	if _, ok := h.(*FileHandler); !ok {
		t.Errorf("expected *FileHandler, got %T", h)
	}
	h.Close()
}

func TestCollectorClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "close-test.jsonl")
	fh, err := NewFileHandler(path)
	if err != nil {
		t.Fatalf("NewFileHandler: %v", err)
	}
	cfg := config.DefaultCollectorConfig()
	c := New(cfg, fh)
	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}

func TestParsePathEmpty(t *testing.T) {
	p := parsePath("")
	if len(p.GetElem()) != 0 {
		t.Errorf("expected empty path, got %d elems", len(p.GetElem()))
	}
}

func TestBuildSubscribeRequestOnceMode(t *testing.T) {
	cfg := config.DefaultCollectorConfig()
	cfg.Collector.Subscriptions = []config.Subscription{
		{Path: "/system/os", Mode: "once"},
	}
	c := New(cfg, NewStdoutHandler())
	req := c.buildSubscribeRequest()
	sub := req.GetSubscribe()
	if sub.Mode != pb.SubscriptionList_ONCE {
		t.Errorf("mode: got %s, want ONCE", sub.Mode)
	}
}

func TestBuildSubscribeRequestPollMode(t *testing.T) {
	cfg := config.DefaultCollectorConfig()
	cfg.Collector.Subscriptions = []config.Subscription{
		{Path: "/system/os", Mode: "poll"},
	}
	c := New(cfg, NewStdoutHandler())
	req := c.buildSubscribeRequest()
	sub := req.GetSubscribe()
	if sub.Mode != pb.SubscriptionList_POLL {
		t.Errorf("mode: got %s, want POLL", sub.Mode)
	}
}

// --- Integration test with real server ---

// testGNMIServer is a minimal server for integration testing.
type testGNMIServer struct {
	pb.UnimplementedGNMIServer
	mc *metrics.Collector
}

func (s *testGNMIServer) Subscribe(stream pb.GNMI_SubscribeServer) error {
	req, err := stream.Recv()
	if err != nil {
		return err
	}
	subList := req.GetSubscribe()
	if subList == nil {
		return nil
	}

	updates := s.mc.Updates()
	resp := &pb.SubscribeResponse{
		Response: &pb.SubscribeResponse_Update{
			Update: &pb.Notification{
				Timestamp: time.Now().UnixNano(),
				Update:    updates,
			},
		},
	}
	if err := stream.Send(resp); err != nil {
		return err
	}
	return stream.Send(&pb.SubscribeResponse{
		Response: &pb.SubscribeResponse_SyncResponse{SyncResponse: true},
	})
}

func TestCollectorEndToEnd(t *testing.T) {
	// Start a test gNMI server with real metrics.
	serverCfg := config.DefaultServerConfig()
	serverCfg.Server.SamplingInterval = 50 * time.Millisecond

	mc := metrics.NewCollector(serverCfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go mc.Start(ctx)
	time.Sleep(100 * time.Millisecond) // let cache populate

	grpcServer := grpc.NewServer()
	pb.RegisterGNMIServer(grpcServer, &testGNMIServer{mc: mc})

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	go grpcServer.Serve(lis)
	defer grpcServer.GracefulStop()

	// Parse the port from the listener address.
	addr := lis.Addr().String()
	host, port, _ := net.SplitHostPort(addr)
	_ = host

	// Connect a collector client directly (not using Run, since that retries forever).
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	client := pb.NewGNMIClient(conn)

	subCtx, subCancel := context.WithTimeout(ctx, 5*time.Second)
	defer subCancel()

	stream, err := client.Subscribe(subCtx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	// Send subscribe request for /system/cpu.
	err = stream.Send(&pb.SubscribeRequest{
		Request: &pb.SubscribeRequest_Subscribe{
			Subscribe: &pb.SubscriptionList{
				Mode: pb.SubscriptionList_ONCE,
				Subscription: []*pb.Subscription{
					{Path: parsePath("/system/cpu")},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	// Read the notification.
	resp, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	notif := resp.GetUpdate()
	if notif == nil {
		t.Fatal("expected Notification")
	}
	if len(notif.Update) == 0 {
		t.Fatal("expected non-empty updates")
	}

	// Verify we can format the output.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.jsonl")
	fh, err := NewFileHandler(outPath)
	if err != nil {
		t.Fatalf("NewFileHandler: %v", err)
	}
	if err := fh.Handle(resp); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	fh.Close()

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "/system/cpu") {
		t.Errorf("output missing /system/cpu path, got: %s", string(data))
	}

	t.Logf("collector test: received %d updates, wrote %d bytes to file, port=%s",
		len(notif.Update), len(data), port)
}
