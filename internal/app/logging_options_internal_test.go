package app

import (
	"bytes"
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/structpb"
)

func logUnaryCallWith(t *testing.T, opts LogOptions) string {
	t.Helper()

	var buf bytes.Buffer

	logger := zerolog.New(&buf)
	ctx := logger.WithContext(metadata.NewIncomingContext(t.Context(), metadata.MD{
		"authorization": []string{"Bearer super-secret"},
		"x-tenant":      []string{"acme"},
	}))

	server := &GRPCServer{logOptions: opts}
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}

	req, err := structpb.NewStruct(map[string]any{"value": "abc"})
	require.NoError(t, err)

	resp, err := structpb.NewStruct(map[string]any{"ok": true})
	require.NoError(t, err)

	_, err = server.logUnaryInterceptor(ctx, req, info,
		func(context.Context, any) (any, error) {
			return resp, nil
		})
	require.NoError(t, err)

	return buf.String()
}

func TestLogOptionsDefaultsKeepBodiesAndHideCredentials(t *testing.T) {
	t.Parallel()

	line := logUnaryCallWith(t, DefaultLogOptions())

	require.Contains(t, line, "grpc.request.content")
	require.Contains(t, line, `"value":"abc"`)
	require.Contains(t, line, "grpc.response.content")
	require.Contains(t, line, redactedValue)
	require.NotContains(t, line, "super-secret")
	require.Contains(t, line, "acme")
}

func TestLogOptionsCanDropBodies(t *testing.T) {
	t.Parallel()

	opts := DefaultLogOptions()
	opts.MessageContent = false

	line := logUnaryCallWith(t, opts)

	require.NotContains(t, line, "grpc.request.content")
	require.NotContains(t, line, "grpc.response.content")
	require.Contains(t, line, "grpc.metadata")
}

func TestLogUnaryFilteredLevelSkipsProtoJSON(t *testing.T) {
	t.Parallel()

	var (
		buf  bytes.Buffer
		seen atomic.Int32
	)

	logger := zerolog.New(&buf).Level(zerolog.ErrorLevel)
	ctx := logger.WithContext(t.Context())
	message, err := structpb.NewStruct(map[string]any{"value": "тест"})
	require.NoError(t, err)

	request := &countedProtoMessage{Message: message, calls: &seen}
	info := &grpc.UnaryServerInfo{FullMethod: "/pkg.Service/Method"}
	handlerCalled := false

	response, err := logUnaryCall(ctx, request, info, func(context.Context, any) (any, error) {
		handlerCalled = true

		return request, nil
	}, DefaultLogOptions())

	require.NoError(t, err)
	require.True(t, handlerCalled)
	require.Same(t, request, response)
	require.Zero(t, seen.Load())
	require.Empty(t, buf.String())
}

func TestLogStreamFilteredLevelSkipsProtoJSON(t *testing.T) {
	t.Parallel()

	var (
		buf  bytes.Buffer
		seen atomic.Int32
	)

	logger := zerolog.New(&buf).Level(zerolog.ErrorLevel)
	ctx := logger.WithContext(t.Context())
	message, err := structpb.NewStruct(map[string]any{"value": "тест"})
	require.NoError(t, err)

	request := &countedProtoMessage{Message: message, calls: &seen}
	stream := contextServerStream{ServerStream: noopServerStream{}, ctx: ctx}
	info := &grpc.StreamServerInfo{FullMethod: "/pkg.Service/Stream"}

	err = logStreamCall(ctx, nil, stream, info, func(_ any, stream grpc.ServerStream) error {
		return stream.SendMsg(request)
	}, DefaultLogOptions())

	require.NoError(t, err)
	require.Zero(t, seen.Load())
	require.Empty(t, buf.String())
}

func TestLogOptionsCanKeepCredentials(t *testing.T) {
	t.Parallel()

	opts := DefaultLogOptions()
	opts.RedactMetadata = false

	line := logUnaryCallWith(t, opts)

	require.Contains(t, line, "super-secret")
	require.NotContains(t, line, redactedValue)
}

func TestLogOptionsHonourConfiguredKeys(t *testing.T) {
	t.Parallel()

	line := logUnaryCallWith(t, LogOptions{RedactMetadata: true, RedactKeys: []string{"x-tenant"}, MessageContent: true})

	require.Contains(t, line, "super-secret")
	require.NotContains(t, line, "acme")
	require.Contains(t, line, redactedValue)
}

func TestLogOptionsStreamRespectsSettings(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	logger := zerolog.New(&buf)
	ctx := logger.WithContext(metadata.NewIncomingContext(t.Context(), metadata.MD{
		"authorization": []string{"Bearer super-secret"},
	}))

	server := &GRPCServer{logOptions: DefaultLogOptions()}
	info := &grpc.StreamServerInfo{FullMethod: "/pkg.Service/Stream"}

	err := server.logStreamInterceptor(nil, contextServerStream{ctx: ctx}, info,
		func(any, grpc.ServerStream) error { return nil })
	require.NoError(t, err)

	line := buf.String()
	require.Contains(t, line, "grpc.metadata")
	require.Contains(t, line, redactedValue)
	require.NotContains(t, line, "super-secret")
	require.Contains(t, line, "grpc.request.content")
}

func TestLogStreamRetainsDistinctMessageContent(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	ctx := zerolog.New(&buf).WithContext(t.Context())
	stream := contextServerStream{ServerStream: noopServerStream{}, ctx: ctx}
	info := &grpc.StreamServerInfo{FullMethod: "/pkg.Service/Stream"}
	first, err := structpb.NewStruct(map[string]any{"value": "first"})
	require.NoError(t, err)
	second, err := structpb.NewStruct(map[string]any{"value": "second"})
	require.NoError(t, err)

	err = logStreamCall(ctx, nil, stream, info, func(_ any, stream grpc.ServerStream) error {
		require.NoError(t, stream.SendMsg(first))

		return stream.SendMsg(second)
	}, DefaultLogOptions())
	require.NoError(t, err)

	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(buf.Bytes(), &fields))

	var responses []map[string]any
	require.NoError(t, json.Unmarshal(fields["grpc.response.content"], &responses))
	require.Equal(t, []map[string]any{{"value": "first"}, {"value": "second"}}, responses)
}

func TestLogOptionsCanDropStreamBodies(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	ctx := zerolog.New(&buf).WithContext(
		metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-tenant", "acme")),
	)
	opts := DefaultLogOptions()
	opts.MessageContent = false

	stream := contextServerStream{ServerStream: noopServerStream{}, ctx: ctx}
	info := &grpc.StreamServerInfo{FullMethod: "/pkg.Service/Stream"}
	captures := true

	err := logStreamCall(ctx, nil, stream, info, func(_ any, stream grpc.ServerStream) error {
		captures = stream.(*loggingStream).captureContent //nolint:forcetypeassert

		return stream.SendMsg("response")
	}, opts)
	require.NoError(t, err)
	require.False(t, captures)
	require.NotContains(t, buf.String(), "grpc.request.content")
	require.Contains(t, buf.String(), "grpc.metadata")
}

type countedProtoMessage struct {
	proto.Message

	calls *atomic.Int32
}

//nolint:ireturn
func (m *countedProtoMessage) ProtoReflect() protoreflect.Message {
	m.calls.Add(1)

	return m.Message.ProtoReflect()
}

type contextServerStream struct {
	grpc.ServerStream

	ctx context.Context //nolint:containedctx
}

func (s contextServerStream) Context() context.Context { return s.ctx }
