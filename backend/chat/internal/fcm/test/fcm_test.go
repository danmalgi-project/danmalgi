package test

import (
	"path/filepath"
	"testing"

	"github.com/danmalgi-project/danmalgi-chat-server/internal/fcm"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/util/rootdir"
	"github.com/stretchr/testify/assert"
)

func TestCredentialsPath_UsesEnvWhenSet(t *testing.T) {
	t.Setenv("FIREBASE_CREDENTIALS_FILE", "/secrets/firebase.json")

	assert.Equal(t, "/secrets/firebase.json", fcm.CredentialsPath())
}

func TestCredentialsPath_FallsBackToProjectRoot(t *testing.T) {
	t.Setenv("FIREBASE_CREDENTIALS_FILE", "")

	assert.Equal(t, filepath.ToSlash(filepath.Join(rootdir.Get(), "firebase.json")), filepath.ToSlash(fcm.CredentialsPath()))
}
