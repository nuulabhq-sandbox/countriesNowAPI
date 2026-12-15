package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func matches(name, iso2, actualName, actualISO string) bool {
	if iso2 != "" {
		return strings.EqualFold(strings.TrimSpace(iso2), strings.TrimSpace(actualISO))
	}
	return strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(actualName))
}

func missingCountry() *web.Response { return failure(400, "missing param (country or iso2)") }

type dial struct {
	Name string `json:"name"`
	Code string `json:"code"`
	Dial string `json:"dial_code"`
}

type iso struct {
	Name string `json:"name"`
	ISO2 string `json:"Iso2"`
	ISO3 string `json:"Iso3"`
}

type details struct {
	Name     string  `json:"name"`
	ISO2     string  `json:"iso2"`
	ISO3     string  `json:"iso3"`
	Currency *string `json:"currency,omitzero"`
	Unicode  *string `json:"unicodeFlag,omitzero"`
	Capital  *string `json:"capital,omitzero"`
}

func registerCountries(api *routing.Router) {
	var dials []dial
	var positions []position
	for _, c := range codes {
		dials = append(dials, dial{c.Name, c.Code, c.Dial})
		positions = append(positions, position{c.Name, c.ISO2, c.Latitude, c.Longitude})
	}
	var isos []iso
	for _, f := range flags {
		isos = append(isos, iso{f.Name, f.ISO2, f.ISO3})
	}
	var currencies, unicodeFlags, capitalList []details
	for _, c := range countries {
		currencies = append(currencies, details{Name: c.Name, ISO2: c.ISO2, ISO3: c.ISO3, Currency: &c.Currency})
		unicodeFlags = append(unicodeFlags, details{Name: c.Name, ISO2: c.ISO2, ISO3: c.ISO3, Unicode: &c.Unicode})
		capitalList = append(capitalList, details{Name: c.Name, ISO2: c.ISO2, ISO3: c.ISO3, Capital: &c.Capital})
	}
	detailKeys := func(c details) (string, string) { return c.Name, c.ISO2 }
	registerLookup(api, "/codes", dials, func(d dial) (string, string) { return d.Name, d.Code },
		"countries and codes retrieved", "%s dial code retrieved")
	registerLookup(api, "/iso", isos, func(c iso) (string, string) { return c.Name, c.ISO2 },
		"countries and ISO codes retrieved", "country's ISO code retrieved")
	registerLookup(api, "/positions", positions, func(p position) (string, string) { return p.Name, p.ISO2 },
		"countries and positions retrieved", "country position retrieved")
	registerLookup(api, "/flag/images", flags, func(f flag) (string, string) { return f.Name, f.ISO2 },
		"flags images retrieved", "%s and flag retrieved")
	registerLookup(api, "/flag/unicode", unicodeFlags, detailKeys,
		"countries and unicode flags retrieved", "%s and unicode flag retrieved")
	registerLookup(api, "/currency", currencies, detailKeys,
		"countries and currencies retrieved", "%s and currency retrieved")
	registerLookup(api, "/capital", capitalList, detailKeys,
		"countries and capitals retrieved", "country and capitals retrieved")
	registerLookup(api, "/states", publicStates(), func(c countryStates) (string, string) { return c.Name, c.ISO2 },
		"countries and states retrieved", "states in %s retrieved")
	api.Get("/positions/range/q", rangeQuery(positions))
	api.Get("/info", info)
	api.Get("/random", func(*web.Request) *web.Response {
		return success("retrieved random country", codes[rand.IntN(len(codes))])
	})
}

func registerLookup[T any](api *routing.Router, path string, items []T, keys func(T) (string, string), listMsg, itemMsg string) {
	// Only the capital list is sorted. ISO aliases in the detail endpoint
	// must still resolve to the first record in the original dataset.
	list := items
	if path == "/capital" {
		list = slices.Clone(items)
		slices.SortStableFunc(list, func(a, b T) int {
			x, _ := keys(a)
			y, _ := keys(b)
			return cmp.Compare(strings.ToUpper(x), strings.ToUpper(y))
		})
	}
	api.Get(path, func(*web.Request) *web.Response { return success(listMsg, list) })
	api.Get(path+"/q", func(r *web.Request) *web.Response {
		q := r.URL.Query()
		name, id := q.Get("country"), q.Get("iso2")
		if path == "/iso" {
			if name == "" {
				return failure(400, "missing param (country)")
			}
			id = ""
		}
		if name == "" && id == "" {
			return missingCountry()
		}
		for _, item := range items {
			actual, iso2 := keys(item)
			if matches(name, id, actual, iso2) {
				return success(strings.Replace(itemMsg, "%s", actual, 1), item)
			}
		}
		if path == "/positions" {
			return failure(404, "Country not found")
		}
		return failure(404, "country not found")
	})
}

func number(s string) float64 {
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return math.NaN()
	}
	return n
}

func rangeQuery(positions []position) web.Handler {
	return func(r *web.Request) *web.Response {
		q := r.URL.Query()
		axis, lo, hi := q.Get("type"), q.Get("min"), q.Get("max")
		if axis == "" || lo == "" || hi == "" {
			return failure(400, "missing param (type, min, max)")
		}
		min, max := number(lo), number(hi)
		result := []position{}
		for _, p := range positions {
			value := p.Lat
			if axis == "long" {
				value = p.Long
			}
			v := number(strings.Trim(string(value), `"`))
			if (axis != "lat" && axis != "long") || (v >= min && v <= max) {
				result = append(result, p)
			}
		}
		return success(fmt.Sprintf("countries between %s of (%s and %s)", axis, lo, hi), result)
	}
}

type countryInfo struct {
	Name     string          `json:"name"`
	Currency string          `json:"currency,omitzero"`
	Unicode  string          `json:"unicodeFlag,omitzero"`
	Capital  string          `json:"capital,omitzero"`
	Flag     string          `json:"flag,omitempty"`
	Dial     string          `json:"dialCode,omitempty"`
	Cities   json.RawMessage `json:"cities,omitzero"`
	States   *[]state        `json:"states,omitzero"`
	ISO2     string          `json:"iso2,omitempty"`
	ISO3     string          `json:"iso3,omitempty"`
}

func info(r *web.Request) *web.Response {
	returns := r.URL.Query().Get("returns")
	if returns == "" {
		return failure(400, "you must specify data to fetch e.g ?returns=unicodeFlag,currency,image")
	}
	show := map[string]bool{}
	for key := range strings.SplitSeq(returns, ",") {
		show[strings.TrimSpace(key)] = true
	}
	result := make([]countryInfo, 0, len(countries))
	for _, c := range countries {
		item := countryInfo{Name: c.Name}
		if show["currency"] {
			item.Currency = c.Currency
		}
		if show["unicodeFlag"] {
			item.Unicode = c.Unicode
		}
		if show["capital"] {
			item.Capital = c.Capital
		}
		if show["dialCode"] {
			item.Dial = c.Dial
		}
		if show["iso2"] {
			item.ISO2 = c.ISO2
		}
		if show["iso3"] {
			item.ISO3 = c.ISO3
		}
		if show["flag"] {
			for _, f := range flags {
				if strings.EqualFold(f.Name, c.Name) {
					item.Flag = f.Image
					break
				}
			}
		}
		if show["states"] {
			for _, s := range states {
				if strings.EqualFold(s.Name, c.Name) {
					item.States = &s.States
					break
				}
			}
		}
		if show["cities"] {
			for _, list := range cityLists() {
				if list.Country == c.Name {
					item.Cities = list.Cities
					break
				}
			}
		}
		result = append(result, item)
	}
	return success("countries details: '"+returns+"' have been retrieved", result)
}
