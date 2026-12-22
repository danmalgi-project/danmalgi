package main

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/client"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/db"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/fcm"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/handler"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/manager"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/r2"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/redis"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/server"
	"github.com/danmalgi-project/danmalgi-chat-server/internal/usecase"
	chat_storev1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/private/chat_store/v1"
	chatv1 "github.com/danmalgi-project/danmalgi-chat-server/pkg/gen/public/chat/v1"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/log"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/util/rootdir"
	"github.com/joho/godotenv"
	"go.uber.org/fx"
	"google.golang.org/grpc"
)

func main() {
	root := rootdir.Get()
	godotenv.Load(filepath.Join(root, ".env"))

	fx.New(
		fx.Provide(func() *slog.Logger {
			logDir := os.Getenv("LOG_DIR")
			if logDir == "" {
				logDir = filepath.Join(root, "logs")
			}
			return log.NewLog(logDir)
		}),
		db.Module,
		fcm.Module,
		redis.Module,
		r2.Module,
		server.Module,
		client.Module,
		handler.Module,
		usecase.Module,
		repository.Module,
		manager.Module,
		fx.Invoke(registerGrpcService),
	).Run()
}

func registerGrpcService(
	server *grpc.Server,
	chatHandler *handler.ChatHandler,
	chatStoreHandler *handler.ChatStoreHandler,
) {
	chatv1.RegisterChatServiceServer(server, chatHandler)
	chat_storev1.RegisterChatStoreServiceServer(server, chatStoreHandler)
}
