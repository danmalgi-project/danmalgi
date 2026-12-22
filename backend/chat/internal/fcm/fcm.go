package fcm

import (
	"context"
	"os"
	"path"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/util/rootdir"
	"google.golang.org/api/option"
)

// credentialsFileEnv 는 서비스 계정 키 파일 경로를 지정하는 환경 변수다.
// 키는 이미지에 넣지 않고 컨테이너 실행 시 마운트한다.
const credentialsFileEnv = "FIREBASE_CREDENTIALS_FILE"

// CredentialsPath 는 서비스 계정 키 파일 경로를 돌려준다.
// FIREBASE_CREDENTIALS_FILE 이 비어 있으면 프로젝트 루트의 firebase.json 을 쓴다.
func CredentialsPath() string {
	if p := os.Getenv(credentialsFileEnv); p != "" {
		return p
	}
	return path.Join(rootdir.Get(), "firebase.json")
}

func NewFcm() (*messaging.Client, error) {
	// 1. 서비스 계정 키 파일 로드
	opt := option.WithAuthCredentialsFile(option.ServiceAccount, CredentialsPath())

	// // 2. Firebase 앱 초기화
	app, err := firebase.NewApp(context.Background(), nil, opt)
	if err != nil {
		return nil, err
	}

	// // 3. FCM 클라이언트 생성
	return app.Messaging(context.Background())
}
