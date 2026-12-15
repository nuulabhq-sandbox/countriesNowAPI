package main

import (
	"encoding/json"
	"strings"

	"go.laravel.com/web"
)

func allCities(*web.Request) *web.Response {
	return success("countries and cities retrieved", cityLists())
}

func findGroup(name, iso2 string) *cityGroup {
	groups := cityGroups()
	for i, g := range groups {
		if matches(name, iso2, g.Name, g.ISO2) {
			return &groups[i]
		}
	}
	return nil
}

func citiesByCountry(r *web.Request) *web.Response {
	q := r.URL.Query()
	name, iso2 := q.Get("country"), q.Get("iso2")
	if name == "" && iso2 == "" {
		return missingCountry()
	}
	var list *countryCities
	lists := cityLists()
	for i, c := range lists {
		if matches(name, iso2, c.Country, c.ISO2) {
			list = &lists[i]
			break
		}
	}
	group := findGroup(name, iso2)
	if list == nil && group == nil {
		return failure(404, "country not found")
	}

	var countryName string
	var names []string
	if list != nil {
		countryName = list.Country
		if err := json.Unmarshal(list.Cities, &names); err != nil {
			return web.Fail(err)
		}
	} else {
		countryName = group.Name
	}

	// The v0.1 Turkey lookup by name uses only the standalone list.
	if group != nil && name != "Turkey" {
		var provinces []stateCities
		if err := json.Unmarshal(group.States, &provinces); err != nil {
			return web.Fail(err)
		}
		for _, s := range provinces {
			names = append(names, s.Cities...)
		}
	}

	unique := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, city := range names {
		if !seen[city] {
			seen[city] = true
			unique = append(unique, city)
		}
	}
	return success("cities in "+countryName+" retrieved", unique)
}

func citiesByState(r *web.Request) *web.Response {
	q := r.URL.Query()
	name, province := q.Get("country"), q.Get("state")
	if name == "" {
		return failure(400, "missing param (country)")
	}
	if province == "" {
		return failure(400, "missing param (state)")
	}
	group := findGroup(name, "")
	if group == nil {
		return failure(404, "country not found")
	}
	var provinces []stateCities
	if err := json.Unmarshal(group.States, &provinces); err != nil {
		return web.Fail(err)
	}
	for _, s := range provinces {
		if strings.EqualFold(strings.TrimSpace(s.Name), strings.TrimSpace(province)) {
			return success("cities in state "+province+" of country "+name+" retrieved", s.Cities)
		}
	}
	return failure(404, "state not found")
}
