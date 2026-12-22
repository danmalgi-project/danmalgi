//go:build integration

package test

import (
	"testing"

	. "github.com/danmalgi-project/danmalgi-chat-server/internal/repository"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadCursorRepository_FindNotFound(t *testing.T) {
	session := newTestSession(t)
	repo := NewReadCursorRepository()

	_, ok, err := repo.Find(session, generator.Node.Generate().Int64(), 1)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestReadCursorRepository_UpsertAndFind(t *testing.T) {
	session := newTestSession(t)
	repo := NewReadCursorRepository()
	userID := generator.Node.Generate().Int64()

	require.NoError(t, repo.Upsert(session, userID, 1, 100))
	require.NoError(t, repo.Upsert(session, userID, 1, 200))

	got, ok, err := repo.Find(session, userID, 1)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, int64(200), got)
}

func TestReadCursorRepository_FindAllByUserID(t *testing.T) {
	session := newTestSession(t)
	repo := NewReadCursorRepository()
	userID := generator.Node.Generate().Int64()

	require.NoError(t, repo.Upsert(session, userID, 1, 100))
	require.NoError(t, repo.Upsert(session, userID, 2, 200))
	require.NoError(t, repo.Upsert(session, userID+1, 3, 300))

	got, err := repo.FindAllByUserID(session, userID)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int64{1: 100, 2: 200}, got)
}
