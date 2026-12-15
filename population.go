package main

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func registerPopulation(api *routing.Router) {
	pop := api.Prefix("/population")
	pop.Get("/", func(*web.Request) *web.Response {
		return success("all countries and population 1961 - 2018", []string{})
	})
	pop.Get("/q", func(r *web.Request) *web.Response {
		q := r.URL.Query()
		if q.Get("country") == "" && q.Get("iso3") == "" {
			return failure(400, "missing param (country or iso3)")
		}
		return failure(404, "country data not found")
	})
	pop.Get("/filter/q", func(*web.Request) *web.Response {
		return success("filtered result", []string{})
	})
	pop.Get("/cities", func(*web.Request) *web.Response {
		return success("all cities with population", []string{})
	})
	pop.Get("/cities/q", func(r *web.Request) *web.Response {
		if r.URL.Query().Get("city") == "" {
			return failure(400, "missing param (city)")
		}
		return failure(404, "city data not found")
	})
	pop.Get("/cities/filter/q", func(*web.Request) *web.Response {
		return failure(404, "No results found")
	})
}
