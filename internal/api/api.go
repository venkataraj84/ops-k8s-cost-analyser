// Package api serves the REST endpoints and the WebSocket live stream.
//
// Multi-tenancy: every read resolves a tenant (cluster). The cluster this API
// instance collects directly ("local") is served from the in-memory snapshot
// store for lowest latency; other tenants are read from MongoDB. When Mongo is
// disabled only the local tenant exists.
package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"ops-engine/internal/model"
	"ops-engine/internal/mongostore"
	"ops-engine/internal/store"
)

// Server wraps the HTTP handlers.
type Server struct {
	store        *store.Store
	mongo        *mongostore.Store
	localCluster string
	upgrader     websocket.Upgrader
}

// NewServer builds an API server. mongo may be nil for single-tenant mode.
func NewServer(st *store.Store, mongo *mongostore.Store, localCluster string) *Server {
	return &Server{
		store:        st,
		mongo:        mongo,
		localCluster: localCluster,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// Handler returns the root mux with all routes registered.
func (s *Server) Handler(uiDir string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/v1/clusters", s.handleClusters)
	mux.HandleFunc("/api/v1/summary", s.handleSummary)
	mux.HandleFunc("/api/v1/pods", s.handlePods)
	mux.HandleFunc("/api/v1/nodes", s.handleNodes)
	mux.HandleFunc("/api/v1/namespaces", s.handleNamespaces)
	mux.HandleFunc("/api/v1/recommendations", s.handleRecommendations)
	mux.HandleFunc("/api/v1/clouds", s.handleClouds)
	mux.HandleFunc("/api/v1/snapshot", s.handleSnapshot)
	mux.HandleFunc("/api/v1/trend", s.handleTrend)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/ws", s.handleWS)

	if uiDir != "" {
		fs := http.FileServer(http.Dir(uiDir))
		mux.Handle("/", spaHandler(uiDir, fs))
	}

	return withCORS(mux)
}

// resolveSnapshot returns the snapshot for the requested tenant. An empty or
// local cluster name is served from memory; others from MongoDB.
func (s *Server) resolveSnapshot(ctx context.Context, cluster string) (*model.Snapshot, error) {
	if cluster == "" || cluster == s.localCluster {
		return s.store.Load(), nil
	}
	if s.mongo == nil {
		return nil, nil
	}
	return s.mongo.GetLatest(ctx, cluster)
}

// snapshotFor is a handler helper that resolves the tenant and writes a 404 when
// the tenant is unknown.
func (s *Server) snapshotFor(w http.ResponseWriter, r *http.Request) (*model.Snapshot, bool) {
	cluster := r.URL.Query().Get("cluster")
	snap, err := s.resolveSnapshot(r.Context(), cluster)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return nil, false
	}
	if snap == nil {
		http.Error(w, "unknown cluster", http.StatusNotFound)
		return nil, false
	}
	return snap, true
}

func (s *Server) handleClusters(w http.ResponseWriter, r *http.Request) {
	local := s.store.Load()
	if s.mongo == nil {
		// Single tenant: report the local cluster only.
		writeJSON(w, []model.ClusterInfo{localInfo(local, s.localCluster)})
		return
	}
	infos, err := s.mongo.ListClusters(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	// Ensure the local cluster appears (and is freshest) even before its first
	// Mongo write lands, and mark it as local.
	seen := false
	for i := range infos {
		if infos[i].Cluster == s.localCluster {
			infos[i] = localInfo(local, s.localCluster)
			seen = true
		}
	}
	if !seen {
		infos = append(infos, localInfo(local, s.localCluster))
	}
	writeJSON(w, infos)
}

func localInfo(snap *model.Snapshot, cluster string) model.ClusterInfo {
	return model.ClusterInfo{
		Cluster:           cluster,
		GeneratedAt:       snap.GeneratedAt,
		DataSource:        snap.DataSource,
		NodeCount:         snap.Summary.NodeCount,
		PodCount:          snap.Summary.PodCount,
		NamespaceCount:    snap.Summary.NamespaceCount,
		TotalCostPerMonth: snap.Summary.TotalCostPerMonth,
		PotentialSavings:  snap.Summary.PotentialSavings,
		Local:             true,
	}
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if snap, ok := s.snapshotFor(w, r); ok {
		writeJSON(w, snap)
	}
}

func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	snap, ok := s.snapshotFor(w, r)
	if !ok {
		return
	}
	writeJSON(w, map[string]any{
		"cluster":     snap.Cluster,
		"summary":     snap.Summary,
		"namespaces":  snap.Namespaces,
		"clouds":      snap.Clouds,
		"generatedAt": snap.GeneratedAt,
		"dataSource":  snap.DataSource,
	})
}

func (s *Server) handlePods(w http.ResponseWriter, r *http.Request) {
	if snap, ok := s.snapshotFor(w, r); ok {
		writeJSON(w, snap.Pods)
	}
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	if snap, ok := s.snapshotFor(w, r); ok {
		writeJSON(w, snap.Nodes)
	}
}

func (s *Server) handleNamespaces(w http.ResponseWriter, r *http.Request) {
	if snap, ok := s.snapshotFor(w, r); ok {
		writeJSON(w, snap.Namespaces)
	}
}

func (s *Server) handleRecommendations(w http.ResponseWriter, r *http.Request) {
	if snap, ok := s.snapshotFor(w, r); ok {
		writeJSON(w, snap.Recommendations)
	}
}

func (s *Server) handleClouds(w http.ResponseWriter, r *http.Request) {
	if snap, ok := s.snapshotFor(w, r); ok {
		writeJSON(w, snap.Clouds)
	}
}

func (s *Server) handleTrend(w http.ResponseWriter, r *http.Request) {
	cluster := r.URL.Query().Get("cluster")
	if cluster == "" {
		cluster = s.localCluster
	}
	if s.mongo == nil {
		writeJSON(w, []mongostore.TrendPoint{})
		return
	}
	hours := 24
	if h := r.URL.Query().Get("hours"); h != "" {
		if v, err := strconv.Atoi(h); err == nil && v > 0 {
			hours = v
		}
	}
	points, err := s.mongo.Trend(r.Context(), cluster, time.Now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, points)
}

// handleWS streams snapshots for the requested tenant. The local tenant uses the
// in-memory pub/sub for instant pushes; remote tenants are polled from Mongo.
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	cluster := r.URL.Query().Get("cluster")
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	go drainClient(conn)

	if cluster == "" || cluster == s.localCluster {
		s.streamLocal(conn)
		return
	}
	s.streamRemote(r.Context(), conn, cluster)
}

func (s *Server) streamLocal(conn *websocket.Conn) {
	ch, unsub := s.store.Subscribe()
	defer unsub()

	if err := writeSnapshot(conn, s.store.Load()); err != nil {
		return
	}
	pinger := time.NewTicker(30 * time.Second)
	defer pinger.Stop()

	for {
		select {
		case snap, ok := <-ch:
			if !ok {
				return
			}
			if err := writeSnapshot(conn, snap); err != nil {
				return
			}
		case <-pinger.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (s *Server) streamRemote(ctx context.Context, conn *websocket.Conn, cluster string) {
	if s.mongo == nil {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	var lastSent time.Time
	push := func() bool {
		snap, err := s.mongo.GetLatest(ctx, cluster)
		if err != nil || snap == nil {
			return true
		}
		if snap.GeneratedAt.Equal(lastSent) {
			return true
		}
		lastSent = snap.GeneratedAt
		return writeSnapshot(conn, snap) == nil
	}

	if !push() {
		return
	}
	for range ticker.C {
		if !push() {
			return
		}
	}
}

func drainClient(conn *websocket.Conn) {
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			_ = conn.Close()
			return
		}
	}
}

func writeSnapshot(conn *websocket.Conn, snap *model.Snapshot) error {
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(snap)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: encode error: %v", err)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
