package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	reflectionpb "google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: readiness <service> <address>")
		os.Exit(2)
	}

	conn, err := grpc.NewClient(os.Args[2],
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay: 5 * time.Millisecond, Multiplier: 1, MaxDelay: 5 * time.Millisecond,
			},
			MinConnectTimeout: 50 * time.Millisecond,
		}),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()

	fmt.Println("client-ready")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := waitForService(ctx, reflectionpb.NewServerReflectionClient(conn), os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("service-ready")
}

func waitForService(ctx context.Context, client reflectionpb.ServerReflectionClient, service string) error {
	request := &reflectionpb.ServerReflectionRequest{
		MessageRequest: &reflectionpb.ServerReflectionRequest_ListServices{ListServices: ""},
	}
	retryTimer := time.NewTimer(5 * time.Millisecond)
	defer retryTimer.Stop()

	for {
		streamCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		stream, err := client.ServerReflectionInfo(streamCtx)
		if err == nil {
			if err = stream.Send(request); err == nil {
				response, recvErr := stream.Recv()
				if recvErr == nil {
					for _, got := range response.GetListServicesResponse().GetService() {
						if got.GetName() == service {
							stream.CloseSend()
							cancel()
							return nil
						}
					}
				}
			}
			stream.CloseSend()
		}
		cancel()

		if err := ctx.Err(); err != nil {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-retryTimer.C:
			retryTimer.Reset(5 * time.Millisecond)
		}
	}
}
