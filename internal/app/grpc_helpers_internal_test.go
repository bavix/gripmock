package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/bavix/gripmock/v3/internal/infra/protoset"
	"github.com/bavix/gripmock/v3/internal/infra/stuber"
	"github.com/bavix/gripmock/v3/internal/infra/template"
	"github.com/bavix/gripmock/v3/pkg/plugintest"
)

func createTestMocker(t *testing.T) *grpcMocker {
	t.Helper()

	structDesc := (&structpb.Struct{}).ProtoReflect().Descriptor()
	testRegistry := plugintest.NewRegistry()
	templateEngine := template.New(t.Context(), testRegistry)

	return &grpcMocker{
		budgerigar:     stuber.NewBudgerigar(),
		templateEngine: templateEngine,
		inputDesc:      structDesc,
		outputDesc:     structDesc,
	}
}

func createTestStream(t *testing.T, mocker *grpcMocker) *mockFullServerStream {
	t.Helper()

	inputMsg := dynamicpb.NewMessage(mocker.inputDesc)

	return &mockFullServerStream{
		ctx:              t.Context(),
		sentMessages:     make([]*dynamicpb.Message, 0),
		receivedMessages: []*dynamicpb.Message{inputMsg},
		recvMsgLimit:     1,
	}
}

func TestSplitMethodName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fullMethod string
		service    string
		method     string
	}{
		{"/pkg.Service/Method", "pkg.Service", "Method"},
		{"/helloworld.Greeter/SayHello", "helloworld.Greeter", "SayHello"},
		{"/grpc.health.v1.Health/Check", "grpc.health.v1.Health", "Check"},
		{"", "unknown", "unknown"},
		{"/only", "unknown", "unknown"},
		{"/a/b/extra", "unknown", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.fullMethod, func(t *testing.T) {
			t.Parallel()

			svc, mth := splitMethodName(tt.fullMethod)
			require.Equal(t, tt.service, svc)
			require.Equal(t, tt.method, mth)
		})
	}
}

func TestIsNilInterface(t *testing.T) {
	t.Parallel()

	var (
		nilSlice []int
		nilMap   map[string]int
	)

	tests := []struct {
		name string
		v    any
		want bool
	}{
		{"nil", nil, true},
		{"nil slice", nilSlice, true},
		{"nil map", nilMap, true},
		{"empty slice", []int{}, false},
		{"empty map", map[string]int{}, false},
		{"string", "x", false},
		{"int", 42, false},
		{"struct", struct{}{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := isNilInterface(tt.v)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestStubNotFoundError(t *testing.T) {
	t.Parallel()

	query := stuber.Query{
		Service: "TestSvc",
		Method:  "TestMethod",
		Input:   []map[string]any{{"id": "1"}},
	}

	err := NewErrorFormatter().FormatStubNotFoundError(query, &stuber.Result{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "TestSvc")
	require.Contains(t, err.Error(), "TestMethod")
}

func TestGetPeerAddress(t *testing.T) {
	t.Parallel()

	t.Run("nil peer", func(t *testing.T) {
		t.Parallel()

		require.Equal(t, "unknown", getPeerAddress(nil))
	})

	t.Run("peer with nil addr", func(t *testing.T) {
		t.Parallel()

		require.Equal(t, "unknown", getPeerAddress(&peer.Peer{}))
	})

	t.Run("peer with addr", func(t *testing.T) {
		t.Parallel()

		addr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:0")
		require.NoError(t, err)

		p := &peer.Peer{Addr: addr}
		got := getPeerAddress(p)
		require.NotEqual(t, "unknown", got)
		require.Contains(t, got, "127.0.0.1")
	})
}

func TestProtoToJSON(t *testing.T) {
	t.Parallel()

	t.Run("nil message", func(t *testing.T) {
		t.Parallel()

		require.Nil(t, protoToJSON(nil))
	})

	t.Run("non proto message", func(t *testing.T) {
		t.Parallel()

		require.Nil(t, protoToJSON("not a proto"))
	})

	t.Run("valid proto message", func(t *testing.T) {
		t.Parallel()

		msg := wrapperspb.String("hello")
		got := protoToJSON(msg)
		require.NotNil(t, got)
		require.Contains(t, string(got), "hello")
	})
}

func TestProtoToJSONAppendMatchesProtoToJSON(t *testing.T) {
	t.Parallel()

	message := wrapperspb.String("hello")
	encoded, err := protoset.GlobalTypeResolver().MarshalProtoNames(message)
	require.NoError(t, err)

	want := []byte("prefix:")
	want = append(want, encoded...)

	require.Equal(t, want, protoToJSONAppend([]byte("prefix:"), message))

	var typedNil *wrapperspb.StringValue
	require.Nil(t, protoToJSONAppend(nil, typedNil))
	require.Nil(t, protoToJSONAppend(nil, "not a proto"))
	require.Nil(t, protoToJSONAppend(nil, wrapperspb.String(string([]byte{0xff}))))
}

func TestProtoToMapAndReflectConversionKeepDifferentNumericTypes(t *testing.T) {
	t.Parallel()

	message := &descriptorpb.FileDescriptorProto{PublicDependency: []int32{2}}
	jsonMap := protoToMap(message)
	reflectMap := convertToMapWithDepth(message, defaultConvertDepth)

	require.Equal(t, []any{float64(2)}, jsonMap["public_dependency"])
	require.Equal(t, []any{json.Number("2")}, reflectMap["public_dependency"])
}

var errFakeStreamBroken = errors.New("stream broken")

type fakeClientStream struct {
	header    metadata.MD
	headerErr error
	trailer   metadata.MD
}

func (s *fakeClientStream) Header() (metadata.MD, error) { return s.header, s.headerErr }
func (s *fakeClientStream) Trailer() metadata.MD         { return s.trailer }
func (s *fakeClientStream) CloseSend() error             { return nil }
func (s *fakeClientStream) Context() context.Context     { return context.Background() }
func (s *fakeClientStream) SendMsg(any) error            { return nil }
func (s *fakeClientStream) RecvMsg(any) error            { return nil }

func TestResponseHeadersFromClientStream(t *testing.T) {
	t.Parallel()

	t.Run("nil stream", func(t *testing.T) {
		t.Parallel()

		require.Nil(t, responseHeadersFromClientStream(nil))
	})

	t.Run("header and trailer merged", func(t *testing.T) {
		t.Parallel()

		got := responseHeadersFromClientStream(&fakeClientStream{
			header:  metadata.Pairs("x-header", "h"),
			trailer: metadata.Pairs("x-trailer", "t"),
		})
		require.Equal(t, map[string]string{"x-header": "h", "x-trailer": "t"}, got)
	})

	t.Run("header error falls back to trailer", func(t *testing.T) {
		t.Parallel()

		got := responseHeadersFromClientStream(&fakeClientStream{
			headerErr: errFakeStreamBroken,
			trailer:   metadata.Pairs("x-trailer", "t"),
		})
		require.Equal(t, map[string]string{"x-trailer": "t"}, got)
	})
}

func TestToLogArray(t *testing.T) {
	t.Parallel()

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		arr := toLogArray()
		require.NotNil(t, arr)
	})

	t.Run("with values", func(t *testing.T) {
		t.Parallel()

		arr := toLogArray("a", 1, true)
		require.NotNil(t, arr)
	})

	t.Run("skips nil", func(t *testing.T) {
		t.Parallel()

		arr := toLogArray("a", nil, 1)
		require.NotNil(t, arr)
	})
}
