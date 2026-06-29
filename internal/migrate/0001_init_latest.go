package migrate

import (
	"context"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// 0001: the "latest" collection holds exactly one snapshot per tenant (cluster).
// A unique index on "cluster" enforces one-document-per-tenant and powers the
// cluster selector / cross-tenant reads.
func init() {
	Register(Migration{
		Version: 1,
		Name:    "init_latest_collection",
		Up: func(ctx context.Context, db *mongo.Database) error {
			if err := ignoreNamespaceExists(db.CreateCollection(ctx, "latest")); err != nil {
				return err
			}
			_, err := db.Collection("latest").Indexes().CreateOne(ctx, mongo.IndexModel{
				Keys:    bson.D{{Key: "cluster", Value: 1}},
				Options: options.Index().SetUnique(true).SetName("uniq_cluster"),
			})
			return err
		},
	})
}
