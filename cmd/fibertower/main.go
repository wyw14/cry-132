package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wyw14/cry-132/internal/api"
	"github.com/wyw14/cry-132/internal/service"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run() error {
	address := flag.String("addr", "127.0.0.1:21232", "listen address")
	dataDirectory := flag.String("data", "./data", "persistent data directory")
	shutdownTimeout := flag.Duration("shutdown-timeout", 5*time.Second, "shutdown timeout")
	flag.Parse()
	if *address == "" || *dataDirectory == "" || *shutdownTimeout <= 0 {
		return errors.New("server arguments are invalid")
	}
	runtime, err := service.Open(service.DefaultConfig(*dataDirectory))
	if err != nil {
		return fmt.Errorf("open FiberTower runtime: %w", err)
	}
	server, err := api.NewServer(runtime)
	if err != nil {
		return fmt.Errorf("create FiberTower API: %w", err)
	}
	httpServer := &http.Server{
		Addr:              *address,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- httpServer.ListenAndServe()
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	select {
	case serveErr := <-serveErrors:
		if !errors.Is(serveErr, http.ErrServerClosed) {
			return fmt.Errorf("serve FiberTower API: %w", serveErr)
		}
		return nil
	case <-stop:
	}
	ctx, cancel := context.WithTimeout(context.Background(), *shutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown FiberTower API: %w", err)
	}
	if err := runtime.Save(); err != nil {
		return fmt.Errorf("save FiberTower runtime: %w", err)
	}
	return nil
}
