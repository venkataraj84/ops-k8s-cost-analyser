// Command server is the ops-engine entrypoint: it starts the monitoring agent
// and serves the API, WebSocket stream, and React UI from a single binary.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ops-engine/internal/agent"
	"ops-engine/internal/api"
	"ops-engine/internal/cloud"
	"ops-engine/internal/collector"
	"ops-engine/internal/config"
	"ops-engine/internal/mongostore"
	"ops-engine/internal/store"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("ops-engine ")

	cfg := config.Load()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Optional MongoDB persistence enables multi-tenant (cross-cluster) reads.
	// Connecting also applies schema migrations.
	var mongo *mongostore.Store
	if cfg.MongoURI != "" {
		m, err := mongostore.Connect(ctx, cfg.MongoURI, cfg.MongoDB)
		if err != nil {
			if cfg.MigrateOnly {
				log.Fatalf("migrate-only: %v", err)
			}
			log.Printf("mongo: connection failed (%v); running single-tenant in-memory", err)
		} else {
			log.Printf("mongo: connected (db=%s); migrations applied; multi-tenant persistence enabled", cfg.MongoDB)
			mongo = m
			defer func() { _ = mongo.Close(context.Background()) }()
		}
	} else if cfg.MigrateOnly {
		log.Fatalf("migrate-only requires OPS_MONGO_URI")
	} else {
		log.Printf("mongo: OPS_MONGO_URI not set; running single-tenant in-memory")
	}

	// Migrate-only mode (Helm hook / CI): migrations have run, so exit.
	if cfg.MigrateOnly {
		log.Printf("migrate-only: migrations complete; exiting")
		return
	}

	st := store.New()
	coll := collector.Build(cfg)
	clouds := cloud.Build(cfg)
	ag := agent.New(cfg, coll, clouds, st, mongo)

	go ag.Run(ctx)

	uiDir := os.Getenv("OPS_UI_DIR")
	if uiDir == "" {
		uiDir = "web/dist"
	}
	if _, err := os.Stat(uiDir); err != nil {
		// No built UI present; API/WS still work.
		log.Printf("ui directory %q not found; serving API only", uiDir)
		uiDir = ""
	}

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.NewServer(st, mongo, cfg.ClusterName).Handler(uiDir),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on %s (cluster=%s, collector=%s, rec-window=%s)", cfg.ListenAddr, cfg.ClusterName, coll.Name(), cfg.RecommendationWindow)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Printf("shutting down...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	cancel()
}
