package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"drop-the-needle/backend/internal/game"
	apihttp "drop-the-needle/backend/internal/http"
	"drop-the-needle/backend/internal/spotify"
)

func main() {
	loadDotEnv()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	e := echo.New()
	e.HideBanner = true
	e.Use(middleware.Recover())
	// Log only the path (never query strings, which can contain OAuth codes).
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			err := next(c)
			log.Printf("%s %s -> %d (%s)", c.Request().Method, c.Request().URL.Path, c.Response().Status, time.Since(start).Round(time.Millisecond))
			return err
		}
	})

	spotifyService := spotify.NewService(spotify.ConfigFromEnv())
	cfg := spotifyService.Config()
	if strings.TrimSpace(cfg.ClientID) == "" || strings.TrimSpace(cfg.ClientSecret) == "" {
		log.Printf("warning: SPOTIFY_CLIENT_ID / SPOTIFY_CLIENT_SECRET are not set; Spotify login, playlist inspection, and room creation are unavailable")
	}
	engine := game.NewEngine(spotifyService)
	apihttp.NewServer(engine, spotifyService).Register(e)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	log.Printf("Drop the Needle backend listening on :%s", port)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}
