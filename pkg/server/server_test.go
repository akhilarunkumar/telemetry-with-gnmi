package server

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	pb "github.com/openconfig/gnmi/proto/gnmi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// --- Path matching unit tests ---

func TestPathMatches(t *testing.T) {
	tests := []struct {
		name  string
		sub   *pb.Path
		upd   *pb.Path
		match bool
	}{
		{
			name:  "empty sub matches everything",
			sub:   &pb.Path{},
			upd:   makePBPath("system", "cpu", "utilization"),
			match: true,
		},
		{
			name:  "exact match",
			sub:   makePBPath("system", "cpu", "utilization"),
			upd:   makePBPath("system", "cpu", "utilization"),
			match: true,
		},
		{
			name:  "prefix match",
			sub:   makePBPath("system", "cpu"),
			upd:   makePBPath("system", "cpu", "utilization"),
			match: true,
		},
		{
			name:  "no match different branch",
			sub:   makePBPath("system", "memory"),
			upd:   makePBPath("system", "cpu", "utilization"),
			match: false,
		},
		{
			name:  "sub longer than update",
			sub:   makePBPath("system", "cpu", "utilization", "extra"),
			upd:   makePBPath("system", "cpu", "utilization"),
			match: false,
		},
		{
			name: "key match",
			sub: &pb.Path{Elem: []*pb.PathElem{
				{Name: "system"},
				{Name: "network"},
				{Name: "interfaces", Key: map[string]string{"name": "en0"}},
			}},
			upd: &pb.Path{Elem: []*pb.PathElem{
				{Name: "system"},
				{Name: "network"},
				{Name: "interfaces", Key: map[string]string{"name": "en0"}},
				{Name: "rx-bytes"},
			}},
			match: true,
		},
		{
			name: "key mismatch",
			sub: &pb.Path{Elem: []*pb.PathElem{
				{Name: "system"},
				{Name: "network"},
				{Name: "interfaces", Key: map[string]string{"name": "en0"}},
			}},
			upd: &pb.Path{Elem: []*pb.PathElem{
				{Name: "system"},
				{Name: "network"},
				{Name: "interfaces", Key: map[string]string{"name": "lo0"}},
				{Name: "rx-bytes"},
			}},
			match: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pathMatches(tt.sub, tt.upd)
			if got != tt.match {
				t.Errorf("pathMatches(%s, %s) = %v, want %v",
					pathString(tt.sub), pathString(tt.upd), got, tt.match)
			}
		})
	}
}

func TestFilterUpdates(t *testing.T) {
	updates := []*pb.Update{
		{Path: makePBPath("system", "cpu", "utilization")},
		{Path: makePBPath("system", "memory", "used")},
		{Path: makePBPath("system", "os", "uptime")},
	}

	// Filter to cpu only.
	cpuPath := makePBPath("system", "cpu")
	filtered := filterUpdates(updates, []*pb.Path{cpuPath})
	if len(filtered) != 1 {
		t.Fatalf("expected 1 filtered update, got %d", len(filtered))
	}
	if pathString(filtered[0].Path) != "/system/cpu/utilization" {
		t.Errorf("unexpected path: %s", pathString(filtered[0].Path))
	}

	// Empty filter = all.
	all := filterUpdates(updates, nil)
	if len(all) != 3 {
		t.Errorf("expected 3 updates with nil filter, got %d", len(all))
	}
}

func TestPathString(t *testing.T) {
	tests := []struct {
		path *pb.Path
		want string
	}{
		{nil, "/"},
		{&pb.Path{}, "/"},
		{makePBPath("system", "cpu"), "/system/cpu"},
	}
	for _, tt := range tests {
		got := pathString(tt.path)
		if got != tt.want {
			t.Errorf("pathString: got %s, want %s", got, tt.want)
		}
	}
}

// --- Integration tests using in-process gRPC ---

func startTestServer(t *testing.T) (pb.GNMIClient, func()) {
	t.Helper()

	cfg := config.DefaultServerConfig()
	cfg.Server.SamplingInterval = 50 * time.Millisecond
	cfg.Server.Port = 0 // will use listener-assigned port

	srv := New(cfg)
	pb.RegisterGNMIServer(srv.grpc, srv)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go srv.collector.Start(ctx)

	go func() {
		if err := srv.grpc.Serve(lis); err != nil {
			// normal on graceful stop
		}
	}()

	// Wait for collector to populate cache.
	time.Sleep(100 * time.Millisecond)

	conn, err := grpc.NewClient(
		lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	client := pb.NewGNMIClient(conn)

	cleanup := func() {
		conn.Close()
		cancel()
		srv.grpc.GracefulStop()
		srv.collector.Stop()
	}
	return client, cleanup
}

func TestSubscribeOnce(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	// Subscribe ONCE to /system/cpu.
	err = stream.Send(&pb.SubscribeRequest{
		Request: &pb.SubscribeRequest_Subscribe{
			Subscribe: &pb.SubscriptionList{
				Mode: pb.SubscriptionList_ONCE,
				Subscription: []*pb.Subscription{
					{Path: makePBPath("system", "cpu")},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	// Should receive a Notification with CPU updates.
	resp, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv update: %v", err)
	}
	notif := resp.GetUpdate()
	if notif == nil {
		t.Fatal("expected Notification, got nil")
	}
	if len(notif.Update) == 0 {
		t.Fatal("expected non-empty updates in Notification")
	}
	if notif.Timestamp == 0 {
		t.Error("expected non-zero timestamp")
	}

	// Should receive sync_response.
	resp, err = stream.Recv()
	if err != nil {
		t.Fatalf("Recv sync: %v", err)
	}
	if !resp.GetSyncResponse() {
		t.Error("expected sync_response=true")
	}
}

func TestSubscribeStream(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	err = stream.Send(&pb.SubscribeRequest{
		Request: &pb.SubscribeRequest_Subscribe{
			Subscribe: &pb.SubscriptionList{
				Mode: pb.SubscriptionList_STREAM,
				Subscription: []*pb.Subscription{
					{Path: makePBPath("system", "memory")},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	// Should receive at least the initial snapshot + sync + one streaming update.
	msgCount := 0
	for msgCount < 3 {
		_, err := stream.Recv()
		if err != nil {
			break
		}
		msgCount++
	}

	if msgCount < 3 {
		t.Errorf("expected at least 3 messages (snapshot + sync + update), got %d", msgCount)
	}
}

func TestSubscribePoll(t *testing.T) {
	client, cleanup := startTestServer(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	// Initial subscribe request.
	err = stream.Send(&pb.SubscribeRequest{
		Request: &pb.SubscribeRequest_Subscribe{
			Subscribe: &pb.SubscriptionList{
				Mode: pb.SubscriptionList_POLL,
				Subscription: []*pb.Subscription{
					{Path: makePBPath("system", "os")},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Send subscribe: %v", err)
	}

	// Receive initial snapshot + sync.
	resp, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv initial: %v", err)
	}
	if resp.GetUpdate() == nil {
		t.Fatal("expected initial Notification")
	}
	resp, err = stream.Recv()
	if err != nil {
		t.Fatalf("Recv sync: %v", err)
	}
	if !resp.GetSyncResponse() {
		t.Error("expected sync_response after initial snapshot")
	}

	// Send a Poll.
	err = stream.Send(&pb.SubscribeRequest{
		Request: &pb.SubscribeRequest_Poll{
			Poll: &pb.Poll{},
		},
	})
	if err != nil {
		t.Fatalf("Send poll: %v", err)
	}

	// Should get another update + sync.
	resp, err = stream.Recv()
	if err != nil {
		t.Fatalf("Recv poll update: %v", err)
	}
	if resp.GetUpdate() == nil {
		t.Fatal("expected Notification after Poll")
	}
	resp, err = stream.Recv()
	if err != nil {
		t.Fatalf("Recv poll sync: %v", err)
	}
	if !resp.GetSyncResponse() {
		t.Error("expected sync_response after Poll")
	}
}

// makePBPath is a test helper to build a gNMI Path from element names.
func makePBPath(elems ...string) *pb.Path {
	pe := make([]*pb.PathElem, len(elems))
	for i, e := range elems {
		pe[i] = &pb.PathElem{Name: e}
	}
	return &pb.Path{Elem: pe}
}
