package main

import (
	"context"
	"database/sql"
	"log"

	"github.com/MediStatTech/commitplan"
	"github.com/MediStatTech/commitplan/drivers/postgres"
	_ "github.com/lib/pq"
)

const (
	StoreMain int = iota
)

func main() {
	ctx := context.Background()

	db, err := sql.Open("postgres", "postgres://user:pass@localhost/mydb?sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	store := postgres.NewPostgresStore(StoreMain, db)
	committer := commitplan.NewCommitter(
		commitplan.WithStoreTyped(StoreMain, store),
	)

	plan := &commitplan.Plan{}
	handle := postgres.HandleByKey(StoreMain)

	handle.Add(plan,
		postgres.NewMutation(`INSERT INTO users (name, email) VALUES ($1, $2)`, "Alice", "alice@example.com"),
		postgres.NewMutation(`INSERT INTO users (name, email) VALUES ($1, $2)`, "Bob", "bob@example.com"),
		postgres.NewMutation(`UPDATE users SET active = true WHERE email = $1`, "alice@example.com"),
	)

	if err := committer.ApplyTx(ctx, plan); err != nil {
		log.Fatalf("Failed to apply: %v", err)
	}

	log.Println("Success! All mutations applied in a single transaction.")
}
