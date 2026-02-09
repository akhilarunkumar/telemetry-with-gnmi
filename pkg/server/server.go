package server

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/akhilarunkumar/gnmi-telemetry/pkg/config"
	"github.com/akhilarunkumar/gnmi-telemetry/pkg/metrics"
	pb "github.com/openconfig/gnmi/proto/gnmi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements the gNMI gRPC service backed by system metrics.
type Server struct {
	pb.UnimplementedGNMIServer

	cfg       *config.ServerConfig
	collector *metrics.Collector
	grpc      *grpc.Server
}

// New creates a Server from the given configuration.
func New(cfg *config.ServerConfig) *Server {
	return &Server{
		cfg:       cfg,
		collector: metrics.NewCollector(cfg),
		grpc:      grpc.NewServer(),
	}
}

// Start begins the metrics collector and the gRPC listener.
// It blocks until the server is stopped or an error occurs.
func (s *Server) Start(ctx context.Context) error {
	// Start metrics collection in background.
	go s.collector.Start(ctx)

	// Register gNMI service.
	pb.RegisterGNMIServer(s.grpc, s)

	addr := s.cfg.ServerListenAddr()
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	log.Printf("gnmi server listening on %s (sampling %s)", addr, s.cfg.Server.SamplingInterval)

	// Shut down gRPC server when context is cancelled.
	go func() {
		<-ctx.Done()
		log.Println("gnmi server: shutting down")
		s.grpc.GracefulStop()
	}()

	if err := s.grpc.Serve(lis); err != nil {
		return fmt.Errorf("grpc serve: %w", err)
	}
	return nil
}

// Stop gracefully stops the gRPC server and the metrics collector.
func (s *Server) Stop() {
	s.grpc.GracefulStop()
	s.collector.Stop()
}

// Capabilities is a stub — not required for this telemetry use case.
func (s *Server) Capabilities(ctx context.Context, req *pb.CapabilityRequest) (*pb.CapabilityResponse, error) {
	return nil, status.Error(codes.Unimplemented, "Capabilities not implemented")
}

// Get is a stub — not required for this telemetry use case.
func (s *Server) Get(ctx context.Context, req *pb.GetRequest) (*pb.GetResponse, error) {
	return nil, status.Error(codes.Unimplemented, "Get not implemented")
}

// Set is a stub — not required for this telemetry use case.
func (s *Server) Set(ctx context.Context, req *pb.SetRequest) (*pb.SetResponse, error) {
	return nil, status.Error(codes.Unimplemented, "Set not implemented")
}
