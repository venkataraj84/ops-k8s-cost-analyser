// Command migrate applies (or reports the status of) MongoDB schema migrations.
//
//	OPS_MONGO_URI=mongodb://localhost:27017 go run ./cmd/migrate        # apply
//	OPS_MONGO_URI=mongodb://localhost:27017 go run ./cmd/migrate status # report
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"ops-engine/internal/config"
	"ops-engine/internal/migrate"
)

func main() {
	log.SetFlags(0)
	cfg := config.Load()
	if cfg.MongoURI == "" {
		log.Fatal("OPS_MONGO_URI is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	if err := client.Ping(ctx, nil); err != nil {
		log.Fatalf("ping: %v", err)
	}
	db := client.Database(cfg.MongoDB)

	if len(os.Args) > 1 && os.Args[1] == "status" {
		rows, err := migrate.Status(ctx, db)
		if err != nil {
			log.Fatalf("status: %v", err)
		}
		fmt.Printf("migrations (db=%s):\n", cfg.MongoDB)
		for _, r := range rows {
			state := "pending"
			if r.Applied {
				state = "applied"
			}
			fmt.Printf("  %04d  %-28s  %s\n", r.Version, r.Name, state)
		}
		return
	}

	results, err := migrate.Run(ctx, db)
	if err != nil {
		log.Fatalf("migrate: %v", err)
	}
	applied := 0
	for _, r := range results {
		if r.Applied {
			applied++
			fmt.Printf("applied  %04d_%s\n", r.Version, r.Name)
		}
	}
	fmt.Printf("done: %d applied, %d already up-to-date\n", applied, len(results)-applied)
}
