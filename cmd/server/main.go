package main

import (
	"context"
	"errors"
	"example.com/cry063/offlinepack/internal/application"
	"example.com/cry063/offlinepack/internal/config"
	"example.com/cry063/offlinepack/internal/platform"
	httpapi "example.com/cry063/offlinepack/internal/transport/http"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg := config.Load()
	log, err := platform.Logger(cfg.Env)
	if err != nil {
		panic(err)
	}
	defer log.Sync()
	store := repositoryStore()
	if err := platform.Seed(context.Background(), store); err != nil {
		log.Fatal("seed failed")
	}
	app := application.New(store)
	router := httpapi.Routes(app, log)
	server := &http.Server{Addr: cfg.Addr, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("http server failed")
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
