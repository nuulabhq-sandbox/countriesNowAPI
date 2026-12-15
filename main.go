package main

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	swagger "github.com/swaggo/files/v2"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

const base = "/api/v0.1/countries"

//go:embed public
var public embed.FS

func newHandler() (http.Handler, error) {
	router := routing.New()
	api := router.Prefix(base).JSON().Limits(web.Limits{Body: 100 << 10, Uploads: 100 << 10})
	registerCountries(api)
	registerPopulation(api)
	api.Get("/", allCities)
	api.Get("/cities/q", citiesByCountry)
	api.Get("/state/cities/q", citiesByState)
	api.Post("/", redirectQuery)
	api.Post("/{path...}", redirectQuery)
	notFound := func(*web.Request) *web.Response { return failure(404, "you seem to be lost") }
	api.Get("/{path...}", notFound)
	router.Fallback(notFound)

	files, err := fs.Sub(public, "public")
	if err != nil {
		return nil, err
	}
	assets := http.FileServerFS(files)
	for _, pattern := range []string{"/", "/openapi.json", "/fonts/{file}", "/img/{file}", "/js/{file}", "/stylesheets/{file}"} {
		router.Handle("GET "+pattern, assets)
	}
	router.Get("/swagger-docs", func(*web.Request) *web.Response { return web.HTML(swaggerPage) })
	router.Handle("GET /swagger-docs/{file}", http.StripPrefix("/swagger-docs", http.FileServerFS(swagger.FS)))

	handler, err := router.Handler()
	if err != nil {
		return nil, err
	}
	// Railway adds one proxy hop. Direct local requests must not be able to
	// choose their own rate-limit key via X-Forwarded-For.
	var proxies web.Proxies
	if os.Getenv("RAILWAY_ENVIRONMENT_ID") != "" {
		proxies, err = web.ParseProxies("*")
		if err != nil {
			return nil, err
		}
	}
	return &web.Kernel{
		Handler: handler.Through(&rateLimiter{}, web.MiddlewareFunc(cors), web.MiddlewareFunc(cacheHeaders)),
		Proxies: proxies, Health: "/up",
	}, nil
}

const swaggerPage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>CountriesNow API</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/swagger-docs/swagger-ui.css"></head>
<body><div id="swagger-ui"></div><script src="/swagger-docs/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url:"/openapi.json",dom_id:"#swagger-ui",validatorUrl:null})</script></body></html>`

func run() error {
	h, err := newHandler()
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: ":" + cmp.Or(os.Getenv("PORT"), "3000"), Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	log.Printf("CountriesNow listening on %s", server.Addr)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(timeout)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
