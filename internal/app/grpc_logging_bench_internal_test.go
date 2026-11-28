package app

import (
	"context"
	"io"
	"runtime"
	"testing"

	"github.com/rs/zerolog"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
)

func BenchmarkLogUnaryContent(b *testing.B) {
	message, err := structpb.NewStruct(map[string]any{
		"customer": map[string]any{
			"id":     "acct-123",
			"name":   "Example User",
			"active": true,
		},
	})
	if err != nil {
		b.Fatal(err)
	}

	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}

	for _, tc := range []struct {
		name  string
		level zerolog.Level
	}{
		{name: "enabled", level: zerolog.InfoLevel},
		{name: "filtered", level: zerolog.ErrorLevel},
	} {
		b.Run(tc.name, func(b *testing.B) {
			ctx := zerolog.New(io.Discard).Level(tc.level).WithContext(b.Context())

			b.ReportAllocs()

			for b.Loop() {
				_, err := logUnaryCall(
					ctx,
					message,
					info,
					func(context.Context, any) (any, error) { return message, nil },
					DefaultLogOptions(),
				)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkGRPCProtoMessageMapConversion(b *testing.B) {
	message := &descriptorpb.FileDescriptorProto{
		Name:             new("service.proto"),
		Package:          new("example.service"),
		Dependency:       []string{"google/protobuf/descriptor.proto", "google/protobuf/empty.proto"},
		PublicDependency: []int32{0, 1},
		Syntax:           new("proto3"),
	}

	b.Run("ProtoJSON", func(b *testing.B) {
		b.ReportAllocs()

		var result map[string]any

		for b.Loop() {
			result = protoToMap(message)
		}

		runtime.KeepAlive(result)
	})

	b.Run("ProtoReflect", func(b *testing.B) {
		b.ReportAllocs()

		var result map[string]any

		for b.Loop() {
			result = convertToMapWithDepth(message, defaultConvertDepth)
		}

		runtime.KeepAlive(result)
	})
}

func BenchmarkLogStreamContent(b *testing.B) {
	messages := make([]any, 8)
	for i := range messages {
		message, err := structpb.NewStruct(map[string]any{
			"value": map[string]any{"index": i, "name": "Example User"},
		})
		if err != nil {
			b.Fatal(err)
		}

		messages[i] = message
	}

	b.Run("marshal-per-message", func(b *testing.B) {
		b.ReportAllocs()

		var result *zerolog.Array
		for b.Loop() {
			result = zerolog.Arr()
			for _, message := range messages {
				result = result.RawJSON(protoToJSON(message))
			}
		}

		runtime.KeepAlive(result)
	})

	b.Run("reuse-call-local-buffer", func(b *testing.B) {
		b.ReportAllocs()

		var result *zerolog.Array
		for b.Loop() {
			result = toLogArray(messages...)
		}

		runtime.KeepAlive(result)
	})
}
