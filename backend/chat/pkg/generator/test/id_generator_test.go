package test

import (
	"testing"
	"time"

	"github.com/bwmarrin/snowflake"
	"github.com/danmalgi-project/danmalgi-chat-server/pkg/generator"
	"github.com/stretchr/testify/assert"
)

// 시각 t 에 생성된 ID 는 MinIDAt(t) 이상, MinIDAt(t+1ms) 미만이다.
func TestMinIDAt_BoundsGeneratedID(t *testing.T) {
	id := generator.Node.Generate().Int64()
	at := generator.TimeOf(id)

	assert.LessOrEqual(t, generator.MinIDAt(at), id)
	assert.Less(t, id, generator.MinIDAt(at.Add(time.Millisecond)))
}

func TestMinIDAt_BeforeEpochIsZero(t *testing.T) {
	assert.Equal(t, int64(0), generator.MinIDAt(time.UnixMilli(snowflake.Epoch)))
	assert.Equal(t, int64(0), generator.MinIDAt(time.Unix(0, 0)))
}

func TestTimeOf_RoundTrip(t *testing.T) {
	at := time.UnixMilli(time.Now().UnixMilli())

	assert.True(t, at.Equal(generator.TimeOf(generator.MinIDAt(at))))
}

func TestTimeOf_GeneratedIDIsNow(t *testing.T) {
	before := time.Now().Add(-time.Second)
	id := generator.Node.Generate().Int64()
	after := time.Now().Add(time.Second)

	at := generator.TimeOf(id)
	assert.True(t, at.After(before) && at.Before(after))
}
