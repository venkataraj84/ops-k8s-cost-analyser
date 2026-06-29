package migrate

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// historyRetention bounds how long per-tenant cost history is kept.
const historyRetention = 30 * 24 * time.Hour

// 0002: the "history" collection stores a compact cost time series per tenant
// for trends. A compound index serves time-range queries and a TTL index expires
// old points automatically.
func init() {
	Register(Migration{
		Version: 2,
		Name:    "init_history_collection",
		Up: func(ctx context.Context, db *mongo.Database) error {
			if err := ignoreNamespaceExists(db.CreateCollection(ctx, "history")); err != nil {
				return err
			}
			_, err := db.Collection("history").Indexes().CreateMany(ctx, []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "cluster", Value: 1}, {Key: "generatedAt", Value: -1}},
					Options: options.Index().SetName("cluster_time"),
				},
				{
					Keys:    bson.D{{Key: "generatedAt", Value: 1}},
					Options: options.Index().SetName("ttl_generatedAt").SetExpireAfterSeconds(int32(historyRetention.Seconds())),
				},
			})
			return err
		},
	})
}
