package db

import (
	"context"
	"os"
	"strconv"

	"github.com/gocql/gocql"
	"go.uber.org/fx"
)

func NewCassandra(lc fx.Lifecycle) *gocql.Session {
	cluster := gocql.NewCluster(os.Getenv("CASSANDRA_HOST"))
	cluster.Keyspace = os.Getenv("CASSANDRA_KEYSPACE")
	cluster.Consistency = gocql.Quorum

	port, err := strconv.Atoi(os.Getenv("CASSANDRA_PORT"))
	if err != nil {
		panic(err)
	}

	cluster.Port = port

	session, err := cluster.CreateSession()
	if err != nil {
		panic(err)
	}

	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			session.Close()
			return nil
		},
	})

	return session
}
