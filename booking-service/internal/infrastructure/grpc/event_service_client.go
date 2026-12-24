package grpc

import (
	"context"
	"fmt"
	"strings"

	eventpb "github.com/Aritiaya50217/High-Concurrency-Ticket-Booking-System/contracts/event/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/resolver"
)

type EventServiceClient struct {
	client eventpb.EventServiceClient
	conn   *grpc.ClientConn
}

type staticResolverBuilder struct {
	addrs []string
}

func (b *staticResolverBuilder) Scheme() string {
	return "event-static"
}

func (b *staticResolverBuilder) Build(target resolver.Target, cc resolver.ClientConn, opts resolver.BuildOptions) (resolver.Resolver, error) {
	addresses := make([]resolver.Address, 0, len(b.addrs))

	for _, addr := range b.addrs {
		addresses = append(addresses, resolver.Address{
			Addr: addr,
		})
	}
	cc.UpdateState(resolver.State{
		Addresses: addresses,
	})

	return &staticResolver{}, nil
}

type staticResolver struct{}

func (*staticResolver) ResolveNow(resolver.ResolveNowOptions) {}

func (*staticResolver) Close() {}

func NewEventServiceClient(addr string) (*EventServiceClient, error) {
	addrs := strings.Split(addr, ",")

	for i := range addrs {
		addrs[i] = strings.TrimSpace(addrs[i])

		if addrs[i] == "" {
			return nil, fmt.Errorf("event service address is empty")
		}
	}

	builder := &staticResolverBuilder{addrs: addrs}

	conn, err := grpc.NewClient(builder.Scheme()+":///event-service",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithResolvers(builder),
		grpc.WithDefaultServiceConfig(
			`{"loadBalancingPolicy":"round_robin"}`,
		))
	if err != nil {
		return nil, err
	}

	client := eventpb.NewEventServiceClient(conn)

	return &EventServiceClient{
		client: client,
		conn:   conn,
	}, nil

}

func (c *EventServiceClient) ReserveSeat(ctx context.Context, eventID, seatID, userID uint) error {
	_, err := c.client.ReserveSeat(ctx, &eventpb.ReserveSeatRequest{
		EventId: uint64(eventID),
		SeatId:  uint64(seatID),
		UserId:  uint64(userID),
	})

	if err != nil {
		return fmt.Errorf("reserve seat via event service: %w", err)
	}
	return nil
}

func (c *EventServiceClient) Close() error {
	return c.conn.Close()
}
