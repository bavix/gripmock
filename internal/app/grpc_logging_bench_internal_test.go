package app

import (
	"context"
	"io"
	"net"
	"testing"

	"github.com/rs/zerolog"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

func BenchmarkUnaryLogInterceptor(b *testing.B) {
	request := &healthgrpc.HealthCheckRequest{Service: "benchmark.Service"}
	response := &healthgrpc.HealthCheckResponse{Status: healthgrpc.HealthCheckResponse_SERVING}
	info := &grpc.UnaryServerInfo{FullMethod: "/benchmark.Service/Check"}
	ctx := zerolog.New(io.Discard).WithContext(context.Background())
	handler := func(_ context.Context, req any) (any, error) {
		if req == nil {
			return nil, status.Error(codes.InvalidArgument, "request is nil")
		}

		return response, nil
	}

	for _, messageContent := range []bool{false, true} {
		name := "message_content=false"
		if messageContent {
			name = "message_content=true"
		}

		b.Run(name, func(b *testing.B) {
			opts := LogOptions{MessageContent: messageContent}

			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				_, err := logUnaryCall(ctx, request, info, handler, opts)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkUnaryRPCLogMessageContent(b *testing.B) {
	for _, messageContent := range []bool{false, true} {
		name := "message_content=false"
		if messageContent {
			name = "message_content=true"
		}

		b.Run(name, func(b *testing.B) {
			ctx := zerolog.New(io.Discard).WithContext(b.Context())
			grpcServer := NewGRPCServer("tcp", "127.0.0.1:0", nil, nil, nil, nil, nil,
				nil, nil, false, 256, nil, nil, DefaultServerLimits())
			grpcServer.SetLogOptions(LogOptions{MessageContent: messageContent})
			server := grpcServer.createServer(ctx)
			grpcServer.setupHealthCheck(ctx, server, nil)

			listener, err := (&net.ListenConfig{}).Listen(b.Context(), "tcp", "127.0.0.1:0")
			if err != nil {
				b.Fatal(err)
			}

			go func() { _ = server.Serve(listener) }()

			conn, err := grpc.NewClient(listener.Addr().String(),
				grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				server.Stop()
				b.Fatal(err)
			}

			b.Cleanup(func() {
				_ = conn.Close()

				server.Stop()
			})

			client := healthgrpc.NewHealthClient(conn)
			request := &healthgrpc.HealthCheckRequest{}

			b.ReportAllocs()
			b.ResetTimer()

			for b.Loop() {
				_, err := client.Check(b.Context(), request)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
