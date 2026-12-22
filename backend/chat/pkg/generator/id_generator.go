package generator

import (
	"time"

	"github.com/bwmarrin/snowflake"
)

var Node *snowflake.Node

func init() {
	node, err := snowflake.NewNode(1)
	if err != nil {
		panic(err)
	}

	Node = node
}

// MinIDAt 은 시각 t(ms) 이후에 생성될 수 있는 가장 작은 ID 를 반환한다.
// t 이후에 생성된 ID 는 모두 MinIDAt(t) 이상이다.
// t 가 snowflake Epoch 이전이면 0 을 반환한다.
func MinIDAt(t time.Time) int64 {
	ms := t.UnixMilli() - snowflake.Epoch
	if ms <= 0 {
		return 0
	}
	return ms << (snowflake.NodeBits + snowflake.StepBits)
}

// TimeOf 는 ID 에 담긴 생성 시각을 반환한다.
func TimeOf(id int64) time.Time {
	ms := (id >> (snowflake.NodeBits + snowflake.StepBits)) + snowflake.Epoch
	return time.UnixMilli(ms)
}
