package server

import (
	"io"
	"log"
	"time"

	pb "github.com/openconfig/gnmi/proto/gnmi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Subscribe implements the gNMI Subscribe RPC.
func (s *Server) Subscribe(stream pb.GNMI_SubscribeServer) error {
	// First message must contain a SubscriptionList.
	req, err := stream.Recv()
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "receiving subscribe request: %v", err)
	}

	subList := req.GetSubscribe()
	if subList == nil {
		return status.Error(codes.InvalidArgument, "first message must be a SubscriptionList")
	}

	// Collect the subscription paths for filtering.
	var subPaths []*pb.Path
	for _, sub := range subList.GetSubscription() {
		subPaths = append(subPaths, sub.GetPath())
	}

	mode := subList.GetMode()
	log.Printf("subscribe: new subscription mode=%s paths=%d", mode, len(subPaths))

	switch mode {
	case pb.SubscriptionList_ONCE:
		return s.handleOnce(stream, subPaths)
	case pb.SubscriptionList_STREAM:
		return s.handleStream(stream, subPaths, subList.GetUpdatesOnly())
	case pb.SubscriptionList_POLL:
		return s.handlePoll(stream, subPaths)
	default:
		return status.Errorf(codes.Unimplemented, "unsupported subscription mode: %s", mode)
	}
}

// handleOnce sends a single snapshot of matching metrics then a sync response.
func (s *Server) handleOnce(stream pb.GNMI_SubscribeServer, subPaths []*pb.Path) error {
	if err := s.sendUpdates(stream, subPaths); err != nil {
		return err
	}
	return s.sendSyncResponse(stream)
}

// handleStream continuously sends metric updates at the sampling interval.
func (s *Server) handleStream(stream pb.GNMI_SubscribeServer, subPaths []*pb.Path, updatesOnly bool) error {
	// Send initial snapshot unless updates_only is set.
	if !updatesOnly {
		if err := s.sendUpdates(stream, subPaths); err != nil {
			return err
		}
		if err := s.sendSyncResponse(stream); err != nil {
			return err
		}
	}

	ticker := time.NewTicker(s.collector.Interval())
	defer ticker.Stop()

	// Also listen for client cancellation or new Poll messages (ignored in STREAM).
	errCh := make(chan error, 1)
	go func() {
		for {
			_, err := stream.Recv()
			if err == io.EOF {
				errCh <- nil
				return
			}
			if err != nil {
				errCh <- err
				return
			}
			// Any further messages in STREAM mode are ignored per spec.
		}
	}()

	for {
		select {
		case <-stream.Context().Done():
			log.Printf("subscribe: stream context done: %v", stream.Context().Err())
			return nil
		case err := <-errCh:
			if err != nil {
				return status.Errorf(codes.Internal, "stream recv: %v", err)
			}
			return nil
		case <-ticker.C:
			if err := s.sendUpdates(stream, subPaths); err != nil {
				return err
			}
		}
	}
}

// handlePoll waits for Poll messages and sends a snapshot for each.
func (s *Server) handlePoll(stream pb.GNMI_SubscribeServer, subPaths []*pb.Path) error {
	// Send initial snapshot.
	if err := s.sendUpdates(stream, subPaths); err != nil {
		return err
	}
	if err := s.sendSyncResponse(stream); err != nil {
		return err
	}

	for {
		req, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return status.Errorf(codes.Internal, "poll recv: %v", err)
		}
		if req.GetPoll() == nil {
			return status.Error(codes.InvalidArgument, "expected Poll message in POLL mode")
		}
		if err := s.sendUpdates(stream, subPaths); err != nil {
			return err
		}
		if err := s.sendSyncResponse(stream); err != nil {
			return err
		}
	}
}

// sendUpdates reads the metric cache, filters by subscription paths,
// and sends a SubscribeResponse with a Notification.
func (s *Server) sendUpdates(stream pb.GNMI_SubscribeServer, subPaths []*pb.Path) error {
	updates := s.collector.Updates()
	filtered := filterUpdates(updates, subPaths)

	if len(filtered) == 0 {
		return nil
	}

	resp := &pb.SubscribeResponse{
		Response: &pb.SubscribeResponse_Update{
			Update: &pb.Notification{
				Timestamp: time.Now().UnixNano(),
				Update:    filtered,
			},
		},
	}
	return stream.Send(resp)
}

// sendSyncResponse sends the sync_response=true marker.
func (s *Server) sendSyncResponse(stream pb.GNMI_SubscribeServer) error {
	return stream.Send(&pb.SubscribeResponse{
		Response: &pb.SubscribeResponse_SyncResponse{
			SyncResponse: true,
		},
	})
}
