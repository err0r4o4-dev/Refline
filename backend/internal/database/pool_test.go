package database

import (
	"context"
	"testing"
)

func TestOpenHonorsExplicitPoolLimit(t *testing.T) {
	pool, err := Open(context.Background(), "postgres://refline@localhost/refline?pool_max_conns=3")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if pool.Config().MaxConns != 3 || pool.Config().MinConns != 0 {
		t.Fatal("explicit serverless pool limit must be honored")
	}
}
