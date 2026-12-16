// 5g-status-api: a small REST API for the subscriber database of an Open5GS 5G core.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	uri := env("MONGO_URI", "mongodb://localhost:27017")
	db := env("MONGO_DB", "open5gs")
	addr := ":" + env("PORT", "8081")

	store, err := NewMongoStore(uri, db)
	if err != nil {
		log.Fatalf("mongo connect: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           NewRouter(store),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("5g-status-api listening on %s (db %s)", addr, db)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	_ = store.Close(shutdownCtx)
}
