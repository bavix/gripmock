package main

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
	reflectionpb "google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
)

func TestWaitForServiceFindsReflectedService(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := grpc.NewServer()
	reflection.Register(server)
	t.Cleanup(server.Stop)

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	client := reflectionpb.NewServerReflectionClient(conn)
	require.NoError(t, waitForService(t.Context(), client, "grpc.reflection.v1alpha.ServerReflection"))
}

func TestWaitForServiceReturnsCanceledContext(t *testing.T) {
	conn, err := grpc.NewClient("127.0.0.1:1", grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = waitForService(ctx, reflectionpb.NewServerReflectionClient(conn), "helloworld.Greeter")
	require.ErrorIs(t, err, context.Canceled)
}
