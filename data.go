package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
)

//go:embed data/*.json
var datasets embed.FS

func readRows[T any](file string) []T {
	b, err := datasets.ReadFile("data/" + file + ".json")
	if err != nil {
		panic(err)
	}
	var rows []T
	if err := json.Unmarshal(b, &rows); err != nil {
		panic(fmt.Errorf("data/%s: %w", file, err))
	}
	return rows
}

type country struct {
	Name     string `json:"name"`
	ISO2     string `json:"iso2"`
	ISO3     string `json:"iso3"`
	Unicode  string `json:"unicodeFlag"`
	Dial     string `json:"dialCode"`
	Currency string `json:"currency"`
	Capital  string `json:"capital"`
}

type code struct {
	Name string `json:"name"`
	Dial string `json:"dial_code"`
	ISO2 string `json:"iso2"`
	Code string `json:"code"`
	// The original API returns some zero coordinates as strings.
	Latitude  json.RawMessage `json:"latitude"`
	Longitude json.RawMessage `json:"longitude"`
}

type flag struct {
	Name  string `json:"name"`
	Image string `json:"flag"`
	ISO2  string `json:"iso2"`
	ISO3  string `json:"iso3"`
}

type state struct {
	ID   json.RawMessage `json:"id,omitempty"`
	Name string          `json:"name"`
	Code *string         `json:"state_code"`
}

type countryStates struct {
	Name   string  `json:"name"`
	ISO3   string  `json:"iso3"`
	ISO2   string  `json:"iso2"`
	States []state `json:"states"`
}

type position struct {
	Name string          `json:"name"`
	ISO2 string          `json:"iso2"`
	Lat  json.RawMessage `json:"lat"`
	Long json.RawMessage `json:"long"`
}

var (
	countries = readRows[country]("countries")
	codes     = readRows[code]("codes")
	flags     = readRows[flag]("flags")
	states    = readRows[countryStates]("states")
)

// /info includes the original state IDs. The two /states endpoints omit them.
func publicStates() []countryStates {
	rows := slices.Clone(states)
	for i, c := range rows {
		rows[i].States = slices.Clone(c.States)
		for j := range rows[i].States {
			rows[i].States[j].ID = nil
		}
	}
	return rows
}

type countryCities struct {
	ISO2    string          `json:"iso2"`
	ISO3    string          `json:"iso3"`
	Country string          `json:"country"`
	Cities  json.RawMessage `json:"cities"`
}

type cityGroup struct {
	Name   string          `json:"name"`
	ISO2   string          `json:"iso2"`
	States json.RawMessage `json:"states"`
}

type stateCities struct {
	Name   string   `json:"name"`
	Cities []string `json:"cities"`
}

var cityLists = sync.OnceValue(func() []countryCities { return readRows[countryCities]("cities") })
var cityGroups = sync.OnceValue(func() []cityGroup { return readRows[cityGroup]("state-cities") })
