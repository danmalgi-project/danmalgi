package fcm

import (
	"context"
	"path"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/util/rootdir"
	"google.golang.org/api/option"
)

func NewFcm() (*messaging.Client, error) {
	// 1. 서비스 계정 키 파일 로드
	opt := option.WithAuthCredentialsFile(option.ServiceAccount, path.Join(rootdir.Get(), "firebase.json"))

	// // 2. Firebase 앱 초기화
	app, err := firebase.NewApp(context.Background(), nil, opt)
	if err != nil {
		return nil, err
	}

	// // 3. FCM 클라이언트 생성
	return app.Messaging(context.Background())
}
