package domain

import (
	"time"
)

type DirectMessage struct {
	ChannelID int64
	UserID    string
	ID        int64
	Content   string
	Filepath  string
	Status    int
	CreatedAt time.Time
	UpdatedAt time.Time
}
