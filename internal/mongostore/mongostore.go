// Package mongostore persists per-tenant (per-cluster) snapshots to MongoDB.
//
// Multi-tenancy model: every snapshot is keyed by its cluster name. The "latest"
// collection holds exactly one document per cluster (upserted each tick) and is
// the source for cross-tenant reads and the cluster selector. The "history"
// collection keeps a TTL-bounded time series of summaries for trends.
package mongostore

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"ops-engine/internal/migrate"
	"ops-engine/internal/model"
)

// Store is a MongoDB-backed tenant snapshot store.
type Store struct {
	client  *mongo.Client
	latest  *mongo.Collection
	history *mongo.Collection
}

// Connect dials MongoDB, verifies the connection, and ensures indexes.
func Connect(ctx context.Context, uri, dbName string) (*Store, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(cctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(cctx, nil); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}

	db := client.Database(dbName)
	// Apply schema migrations (collections + indexes). Idempotent and safe to
	// run from every replica.
	if _, err := migrate.Run(cctx, db); err != nil {
		return nil, fmt.Errorf("migrations: %w", err)
	}

	s := &Store{
		client:  client,
		latest:  db.Collection("latest"),
		history: db.Collection("history"),
	}
	return s, nil
}

// historyPoint is a compact time-series entry for trends.
type historyPoint struct {
	Cluster           string    `bson:"cluster"`
	GeneratedAt       time.Time `bson:"generatedAt"`
	TotalCostPerMonth float64   `bson:"totalCostPerMonth"`
	IdleCostPerMonth  float64   `bson:"idleCostPerMonth"`
	PotentialSavings  float64   `bson:"potentialSavings"`
}

// TrendPoint is returned to API consumers for charting.
type TrendPoint struct {
	GeneratedAt       time.Time `json:"generatedAt"`
	TotalCostPerMonth float64   `json:"totalCostPerMonth"`
	IdleCostPerMonth  float64   `json:"idleCostPerMonth"`
	PotentialSavings  float64   `json:"potentialSavings"`
}

// Save upserts the latest snapshot for its cluster and appends a history point.
func (s *Store) Save(ctx context.Context, snap *model.Snapshot) error {
	if snap.Cluster == "" {
		return fmt.Errorf("snapshot has no cluster name")
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if _, err := s.latest.ReplaceOne(
		cctx,
		bson.M{"cluster": snap.Cluster},
		snap,
		options.Replace().SetUpsert(true),
	); err != nil {
		return fmt.Errorf("upsert latest: %w", err)
	}

	hp := historyPoint{
		Cluster:           snap.Cluster,
		GeneratedAt:       snap.GeneratedAt,
		TotalCostPerMonth: snap.Summary.TotalCostPerMonth,
		IdleCostPerMonth:  snap.Summary.IdleCostPerMonth,
		PotentialSavings:  snap.Summary.PotentialSavings,
	}
	if _, err := s.history.InsertOne(cctx, hp); err != nil {
		return fmt.Errorf("insert history: %w", err)
	}
	return nil
}

// ListClusters returns a lightweight summary of every known tenant.
func (s *Store) ListClusters(ctx context.Context) ([]model.ClusterInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cur, err := s.latest.Find(cctx, bson.M{}, options.Find().SetProjection(bson.M{
		"cluster":                   1,
		"generatedAt":               1,
		"dataSource":                1,
		"summary.nodeCount":         1,
		"summary.podCount":          1,
		"summary.namespaceCount":    1,
		"summary.totalCostPerMonth": 1,
		"summary.potentialSavings":  1,
	}))
	if err != nil {
		return nil, fmt.Errorf("list clusters: %w", err)
	}
	defer cur.Close(cctx)

	var docs []struct {
		Cluster     string               `bson:"cluster"`
		GeneratedAt time.Time            `bson:"generatedAt"`
		DataSource  string               `bson:"dataSource"`
		Summary     model.ClusterSummary `bson:"summary"`
	}
	if err := cur.All(cctx, &docs); err != nil {
		return nil, fmt.Errorf("decode clusters: %w", err)
	}

	out := make([]model.ClusterInfo, 0, len(docs))
	for _, d := range docs {
		out = append(out, model.ClusterInfo{
			Cluster:           d.Cluster,
			GeneratedAt:       d.GeneratedAt,
			DataSource:        d.DataSource,
			NodeCount:         d.Summary.NodeCount,
			PodCount:          d.Summary.PodCount,
			NamespaceCount:    d.Summary.NamespaceCount,
			TotalCostPerMonth: d.Summary.TotalCostPerMonth,
			PotentialSavings:  d.Summary.PotentialSavings,
		})
	}
	return out, nil
}

// GetLatest returns the latest snapshot for a tenant, or nil if not found.
func (s *Store) GetLatest(ctx context.Context, cluster string) (*model.Snapshot, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var snap model.Snapshot
	err := s.latest.FindOne(cctx, bson.M{"cluster": cluster}).Decode(&snap)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get latest: %w", err)
	}
	return &snap, nil
}

// Trend returns history points for a tenant since the given time, oldest first.
func (s *Store) Trend(ctx context.Context, cluster string, since time.Time) ([]TrendPoint, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cur, err := s.history.Find(cctx,
		bson.M{"cluster": cluster, "generatedAt": bson.M{"$gte": since}},
		options.Find().SetSort(bson.D{{Key: "generatedAt", Value: 1}}).SetLimit(2000),
	)
	if err != nil {
		return nil, fmt.Errorf("trend query: %w", err)
	}
	defer cur.Close(cctx)

	var points []historyPoint
	if err := cur.All(cctx, &points); err != nil {
		return nil, fmt.Errorf("decode trend: %w", err)
	}
	out := make([]TrendPoint, 0, len(points))
	for _, p := range points {
		out = append(out, TrendPoint{
			GeneratedAt:       p.GeneratedAt,
			TotalCostPerMonth: p.TotalCostPerMonth,
			IdleCostPerMonth:  p.IdleCostPerMonth,
			PotentialSavings:  p.PotentialSavings,
		})
	}
	return out, nil
}

// Close disconnects the client.
func (s *Store) Close(ctx context.Context) error {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.client.Disconnect(cctx)
}
