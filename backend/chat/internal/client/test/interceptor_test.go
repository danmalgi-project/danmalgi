package test

import (
	"context"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/client"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/server/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func capturedMetadata(t *testing.T, ctx context.Context) metadata.MD {
	t.Helper()
	var captured metadata.MD
	invoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		captured, _ = metadata.FromOutgoingContext(ctx)
		return nil
	}
	err := client.UnaryTokenForwardInterceptor(ctx, "/test.Service/Method", nil, nil, nil, invoker)
	require.NoError(t, err)
	return captured
}

func TestUnaryTokenForwardInterceptor_WithToken(t *testing.T) {
	rawToken := "test.jwt.token"
	ctx := context.WithValue(context.Background(), middleware.TOKEN{}, rawToken)

	md := capturedMetadata(t, ctx)

	vals := md.Get("authorization")
	require.Len(t, vals, 1)
	assert.Equal(t, "Bearer "+rawToken, vals[0])
}

func TestUnaryTokenForwardInterceptor_WithoutToken(t *testing.T) {
	ctx := context.Background()

	md := capturedMetadata(t, ctx)

	assert.Empty(t, md.Get("authorization"))
}
