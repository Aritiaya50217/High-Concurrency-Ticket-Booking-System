package grpc_test

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	eventclient "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/booking-service/internal/infrastructure/grpc"
	eventpb "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/contracts/event/v1"
	"github.com/stretchr/testify/require"
	grpcserver "google.golang.org/grpc"
)

type testEventServer struct {
	eventpb.UnimplementedEventServiceServer

	mu       sync.Mutex
	requests int
	name     string
}

func (s *testEventServer) ReserveSeat(ctx context.Context, req *eventpb.ReserveSeatRequest) (*eventpb.ReserveSeatResponse, error) {
	s.mu.Lock()
	s.requests++
	s.mu.Unlock()

	return &eventpb.ReserveSeatResponse{}, nil
}

func (s *testEventServer) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

func startTestEventServer(t *testing.T, name string) (string, *testEventServer) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := grpcserver.NewServer()

	testServer := &testEventServer{
		name: name,
	}

	eventpb.RegisterEventServiceServer(server, testServer)

	go func() {
		_ = server.Serve(listener)
	}()

	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	return listener.Addr().String(), testServer
}

func TestEventServiceClient_LoadBalancing(t *testing.T) {
	addr1, server1 := startTestEventServer(t, "server-1")
	addr2, server2 := startTestEventServer(t, "server-2")
	addr3, server3 := startTestEventServer(t, "server-3")

	client, err := eventclient.NewEventServiceClient(fmt.Sprintf("%s,%s,%s", addr1, addr2, addr3))

	require.NoError(t, err)

	defer client.Close()

	defer client.Close()

	// Give gRPC resolver/load balancer time to establish connections.
	time.Sleep(500 * time.Millisecond)

	const requestCount = 30

	for i := 0; i < requestCount; i++ {
		err := client.ReserveSeat(context.Background(), 1, uint(i+1), 1)
		require.NoError(t, err)
	}

	count1 := server1.Count()
	count2 := server2.Count()
	count3 := server3.Count()

	t.Logf("requests: server1=%d server2=%d server3=%d",
		count1,
		count2,
		count3,
	)

	require.Greater(t, count1, 0)
	require.Greater(t, count2, 0)
	require.Greater(t, count3, 0)

	require.Equal(t, requestCount, count1+count2+count3)
}
