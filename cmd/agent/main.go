// Command agent is the on-prem Mercurys Fishbowl read-agent: a thin, token-gated
// HTTP proxy that exposes a read-only MySQL query endpoint and a transparent
// Fishbowl REST passthrough. It runs on the customer's machine behind a
// Cloudflare Tunnel; all sync/mapping logic lives in Mercurys.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mercurysbook/fishbowl-db-agent/internal/config"
	"github.com/mercurysbook/fishbowl-db-agent/internal/fishbowl"
	"github.com/mercurysbook/fishbowl-db-agent/internal/server"
)

func main() {
	configPath := flag.String("config", "config.toml", "path to config.toml")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	my, err := fishbowl.NewMySQL(cfg.FishbowlMySQL)
	if err != nil {
		log.Fatalf("mysql init: %v", err)
	}
	defer my.Close()

	proxy, err := fishbowl.NewRESTProxy(cfg.FishbowlRest.BaseURL)
	if err != nil {
		log.Fatalf("rest proxy init: %v", err)
	}

	srv := server.New(cfg, my, proxy)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		// Never log secrets — only non-sensitive connection targets.
		log.Printf("mercurys-fishbowl-db-agent %s listening on %s (mysql=%s:%d/%s rest=%s)",
			server.Version, cfg.ListenAddr, cfg.FishbowlMySQL.Host, cfg.FishbowlMySQL.Port,
			cfg.FishbowlMySQL.Database, cfg.FishbowlRest.BaseURL)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("shutting down…")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
