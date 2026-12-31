package middleware

import (
	"context"
	"log/slog"

	"github.com/danmalgi-project/danmalgi-webrtc-server/internal/domain"
	"github.com/danmalgi-project/danmalgi-webrtc-server/internal/usecase"
	"github.com/danmalgi-project/danmalgi-webrtc-server/pkg/util/token"
	"github.com/grpc-ecosystem/go-grpc-middleware/v2/interceptors/auth"
	"github.com/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type UID struct{}
type DID struct{}
type USER struct{}
type TOKEN struct{}

func AuthMiddleware(logger *slog.Logger, userReader usecase.UserUsecase) func(ctx context.Context) (context.Context, error) {
	return func(ctx context.Context) (context.Context, error) {
		authToken, err := auth.AuthFromMD(ctx, "bearer")
		if err != nil {
			logger.Error("auth token not found", "error", err)
			return nil, status.Error(codes.Unauthenticated, "does not exist auth token")
		}
		ctx = context.WithValue(ctx, TOKEN{}, authToken)

		userID, deviceID, err := token.Validate(authToken)
		if err != nil {
			logger.Error("invalid auth token", "error", err)
			return nil, status.Errorf(codes.Unauthenticated, "invalid auth token: %v", err)
		}

		user, err := userReader.GetUserByID(ctx, *userID)
		if errors.Is(err, domain.ErrUserNotFound) {
			logger.Error("user in auth token not found", "error", err)
			return nil, status.Error(codes.Unauthenticated, "user in auth token not found")
		}
		if err != nil {
			logger.Error("failed to get user", "error", err)
			// api 가 준 status(Unavailable 등)는 그대로 넘긴다. status 가 없는 에러(Redis 장애 등)만 Internal 로 보낸다.
			if _, ok := status.FromError(err); ok {
				return nil, err
			}
			return nil, status.Error(codes.Internal, "failed to get user")
		}

		ctx = context.WithValue(ctx, UID{}, *userID)
		ctx = context.WithValue(ctx, DID{}, *deviceID)
		ctx = context.WithValue(ctx, USER{}, *user)
		return ctx, nil
	}
}
