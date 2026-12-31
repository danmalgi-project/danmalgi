package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/server/middleware"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/logging"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/recovery"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

func loadTLSCredentials() (credentials.TransportCredentials, error) {
	cert_path := os.Getenv("TLS_CERT")
	key_path := os.Getenv("TLS_KEY")

	// Load server's certificate and private key
	serverCert, err := tls.LoadX509KeyPair(cert_path, key_path)
	if err != nil {
		return nil, err
	}

	// Create the credentials and return it
	config := &tls.Config{
		Certificates: []tls.Certificate{serverCert},
		ClientAuth:   tls.NoClientCert,
	}

	return credentials.NewTLS(config), nil
}

// recoverPanic 은 패닉을 스택과 함께 서버 로그에 남기고, 클라이언트에는 내부 정보 없이 Internal 만 돌려준다.
// 기본 handler 는 스택을 클라이언트 응답에 실어 보내고 서버 로그에는 남기지 않는다.
func recoverPanic(logger *slog.Logger) recovery.Option {
	return recovery.WithRecoveryHandlerContext(func(ctx context.Context, p any) error {
		method, _ := grpc.Method(ctx)
		logger.ErrorContext(ctx, "panic recovered", "method", method, "panic", p, "stack", string(debug.Stack()))
		return status.Error(codes.Internal, "internal error")
	})
}

func NewGrpc(logger *slog.Logger, userUsecase usecase.UserUsecase) *grpc.Server {
	opt := []grpc.ServerOption{
		// grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
		// 	MinTime:             15 * time.Second, // ping을 15초 보다 더 자주 보내면 연결을 끊음
		// 	PermitWithoutStream: true,             // stream이 없어도 Ping을 허용 (idle 연결 감시)
		// }),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			// MaxConnectionIdle: , // 커넥션이 x초 만큼 사용하지 않으면 끊음
			// MaxConnectionAge: , // 커넥션 life cycle
			// MaxConnectionAgeGrace: , // 커넥션 끊을 시 유예 시간 (x초 후에 끊음)
			Time:    1 * time.Minute,  // ping을 보내는 주기
			Timeout: 30 * time.Second, // pong timeout
		}),
		// recovery 는 맨 앞(가장 바깥)에 둔다. 뒤에 두면 인증 단계의 패닉을 잡지 못해 프로세스가 죽는다.
		grpc.ChainUnaryInterceptor(
			recovery.UnaryServerInterceptor(recoverPanic(logger)),
			// chat_store.v1.ChatStoreService/* 는 서비스 JWT, 그 외는 기존 사용자 JWT 로 분기.
			middleware.AuthDispatchUnaryInterceptor(
				middleware.AuthMiddleware(logger, userUsecase),
				middleware.ServiceAuthMiddleware(logger),
			),
			logging.UnaryServerInterceptor(middleware.LoggingMiddleware(logger)),
			// grpc.UnaryServerInterceptor(middleware.UnaryErrorMiddleware()),
		),
		grpc.ChainStreamInterceptor(
			recovery.StreamServerInterceptor(recoverPanic(logger)),
			// chat_store.v1.ChatStoreService/* 는 서비스 JWT, 그 외는 기존 사용자 JWT 로 분기.
			middleware.AuthDispatchStreamInterceptor(
				middleware.AuthMiddleware(logger, userUsecase),
				middleware.ServiceAuthMiddleware(logger),
			),
			logging.StreamServerInterceptor(middleware.LoggingMiddleware(logger)),
			// grpc.StreamServerInterceptor(middleware.StreamErrorMiddleware()),
		),
	}

	tls := os.Getenv("TLS")
	isTls, err := strconv.ParseBool(tls)
	if err != nil {
		panic(err)
	}

	if isTls {
		tlsCredentials, err := loadTLSCredentials()
		if err != nil {
			panic(err)
		}

		opt = append(opt, grpc.Creds(tlsCredentials))
	}

	server := grpc.NewServer(opt...)

	reflection.Register(server)

	return server
}

// RegisterHook은 PresenceUsecase(→ Redis 클라이언트)에 의존하므로, fx가 역순으로 멈출 때 Redis Close보다 먼저 OnStop이 돈다.
func RegisterHook(
	lc fx.Lifecycle,
	server *grpc.Server,
	messageQueueManager *manager.MessageQueueManager,
	presenceUsecase usecase.PresenceUsecase,
) {
	refreshCtx, stopRefresh := context.WithCancel(context.Background())
	refreshDone := make(chan struct{})

	// 종료를 시작하면 health가 503을 돌려준다. (HealthHandler)
	var shuttingDown atomic.Bool

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			go func() {
				defer close(refreshDone)
				presenceUsecase.Run(refreshCtx)
			}()

			healthPort := fmt.Sprintf(":%s", os.Getenv("HEALTH_PORT"))
			port := fmt.Sprintf(":%s", os.Getenv("SERVER_PORT"))
			lis, err := net.Listen("tcp", port)
			if err != nil {
				panic(err)
			}

			// grpc server
			go func() {
				if err := server.Serve(lis); err != nil {
					panic(err)
				}
			}()

			// health check server
			go func() {
				http.HandleFunc("/health", HealthHandler(&shuttingDown))

				if err := http.ListenAndServe(healthPort, nil); err != nil {
					panic(err)
				}
			}()

			return nil
		},
		OnStop: func(ctx context.Context) error {
			shuttingDown.Store(true)

			// 진행 중인 Refresh가 LeaveAll 뒤에 ZADD해 구독을 되살리지 않도록 끝날 때까지 기다린다.
			stopRefresh()
			select {
			case <-refreshDone:
			case <-ctx.Done():
			}

			// CloseAll이 큐를 비우므로 Redis에서 지울 구독 목록을 먼저 떠 둔다.
			subscriptions := messageQueueManager.Subscriptions()

			// GracefulStop을 큐를 닫기 전에 시작한다. 리스너를 먼저 닫고 GOAWAY를 보내야,
			// 큐가 닫혀 끊긴 클라이언트가 이 인스턴스로 다시 붙지 않고 다른 인스턴스로 간다.
			// GracefulStop은 열린 스트림이 끝나길 기다리므로 별도 고루틴에서 돌린다.
			stopped := make(chan struct{})
			go func() {
				server.GracefulStop()
				close(stopped)
			}()

			// ReceiveMessage는 상시 스트림이라 큐를 닫아 정상 종료시키지 않으면 GracefulStop이 끝나지 않는다.
			// 위 고루틴보다 먼저 닫혀 재접속이 이 인스턴스에 들어와도, CloseAll 이후의 구독은 곧바로 닫힌다.
			messageQueueManager.CloseAll()

			// 다른 인스턴스가 TTL 동안 이 인스턴스의 유저를 온라인으로 보지 않게 즉시 지운다.
			presenceUsecase.LeaveAll(ctx, subscriptions)

			select {
			case <-stopped:
			case <-ctx.Done():
				server.Stop()
			}
			return nil
		},
	})
}
