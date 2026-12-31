package test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/server"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase/mocks"
	chatv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/chat/v1"
	"github.com/golang-jwt/jwt/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// 인증 단계(GetUserByID)에서 난 패닉이 unary·stream 모두에서 프로세스를 죽이지 않고 codes.Internal 로 응답되는지 확인한다.
// recovery 인터셉터가 인증 인터셉터보다 바깥에 있어야 한다.
func TestGrpc_AuthPanicIsRecovered(t *testing.T) {
	const secret = "test-secret"
	t.Setenv("TLS", "false")
	t.Setenv("JWT_SECRET", secret)

	userUsecase := mocks.NewMockUserUsecase(t)
	userUsecase.EXPECT().
		GetUserByID(mock.Anything, int64(1)).
		Run(func(context.Context, int64) { panic("boom") }).
		Return(nil, nil)

	srv := server.NewGrpc(slog.New(slog.NewTextHandler(io.Discard, nil)), userUsecase)
	chatv1.RegisterChatServiceServer(srv, chatv1.UnimplementedChatServiceServer{})

	lis := bufconn.Listen(1024 * 1024)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })

	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId":   float64(1),
		"deviceId": "device-1",
		"iat":      time.Now().Unix(),
	}).SignedString([]byte(secret))
	require.NoError(t, err)
	ctx := metadata.AppendToOutgoingContext(context.Background(), "authorization", "Bearer "+tok)

	client := chatv1.NewChatServiceClient(conn)

	_, unaryErr := client.MarkAsRead(ctx, &chatv1.MarkAsReadRequest{ChannelId: 1, MessageId: 1})

	var streamErr error
	stream, err := client.ReceiveMessage(ctx, &chatv1.ReceiveMessageRequest{})
	if err == nil {
		_, streamErr = stream.Recv()
	} else {
		streamErr = err
	}

	for name, err := range map[string]error{"unary": unaryErr, "stream": streamErr} {
		assert.Equal(t, codes.Internal, status.Code(err), name)
		assert.NotContains(t, status.Convert(err).Message(), "boom", "%s: 패닉 내용이 클라이언트에 노출되면 안 된다", name)
	}
}
