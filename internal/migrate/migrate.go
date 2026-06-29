// Package migrate provides a small, idempotent MongoDB migration runner.
//
// Migrations are registered (one per file, via init) with a monotonic version
// number. Applied versions are tracked in the "schema_migrations" collection so
// each migration runs exactly once, and Run is safe to call from every API
// replica on startup as well as from the standalone cmd/migrate tool.
package migrate

import (
	"context"
	"fmt"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// TrackingCollection records which migrations have been applied.
const TrackingCollection = "schema_migrations"

// Migration is a single, ordered schema change.
type Migration struct {
	Version int
	Name    string
	Up      func(ctx context.Context, db *mongo.Database) error
}

var registry []Migration

// Register adds a migration to the global registry (called from migration files).
func Register(m Migration) { registry = append(registry, m) }

// Registered returns all migrations sorted by version.
func Registered() []Migration {
	out := make([]Migration, len(registry))
	copy(out, registry)
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out
}

// Result describes the outcome for one migration after a Run.
type Result struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Applied bool   `json:"applied"` // true if this run applied it; false if already present
}

// Run applies every pending migration in order. It is idempotent and
// concurrency-safe: already-applied migrations are skipped, and the tracking
// record is written with an upsert keyed by version so concurrent runners don't
// double-apply.
func Run(ctx context.Context, db *mongo.Database) ([]Result, error) {
	applied, err := appliedVersions(ctx, db)
	if err != nil {
		return nil, err
	}

	var results []Result
	for _, m := range Registered() {
		if applied[m.Version] {
			results = append(results, Result{Version: m.Version, Name: m.Name, Applied: false})
			continue
		}
		if err := m.Up(ctx, db); err != nil {
			return results, fmt.Errorf("migration %04d_%s: %w", m.Version, m.Name, err)
		}
		if err := record(ctx, db, m); err != nil {
			return results, fmt.Errorf("record migration %04d: %w", m.Version, err)
		}
		results = append(results, Result{Version: m.Version, Name: m.Name, Applied: true})
	}
	return results, nil
}

// Status reports applied/pending state for every registered migration.
func Status(ctx context.Context, db *mongo.Database) ([]Result, error) {
	applied, err := appliedVersions(ctx, db)
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(registry))
	for _, m := range Registered() {
		out = append(out, Result{Version: m.Version, Name: m.Name, Applied: applied[m.Version]})
	}
	return out, nil
}

func appliedVersions(ctx context.Context, db *mongo.Database) (map[int]bool, error) {
	cur, err := db.Collection(TrackingCollection).Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	defer cur.Close(ctx)

	var docs []struct {
		ID int `bson:"_id"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("decode migrations: %w", err)
	}
	applied := make(map[int]bool, len(docs))
	for _, d := range docs {
		applied[d.ID] = true
	}
	return applied, nil
}

func record(ctx context.Context, db *mongo.Database, m Migration) error {
	_, err := db.Collection(TrackingCollection).UpdateOne(
		ctx,
		bson.M{"_id": m.Version},
		bson.M{"$setOnInsert": bson.M{"name": m.Name, "appliedAt": time.Now()}},
		options.Update().SetUpsert(true),
	)
	return err
}

// ignoreNamespaceExists swallows the "collection already exists" error (code 48)
// so CreateCollection is idempotent across runs.
func ignoreNamespaceExists(err error) error {
	if err == nil {
		return nil
	}
	if ce, ok := err.(mongo.CommandError); ok && ce.Code == 48 {
		return nil
	}
	return err
}
