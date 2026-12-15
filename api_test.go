package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func testAPI(t *testing.T) http.Handler {
	t.Helper()
	h, err := newHandler()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(t *testing.T, h http.Handler, path string, status int) []byte {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != status {
		t.Fatalf("GET %s: got %d, want %d", path, w.Code, status)
	}
	return w.Body.Bytes()
}

func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(b, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestLists(t *testing.T) {
	h := testAPI(t)
	for path, count := range map[string]int{
		"": 227, "/codes": 242, "/positions": 242, "/states": 246, "/iso": 222,
		"/flag/images": 222, "/flag/unicode": 250, "/currency": 250, "/capital": 250,
		"/population": 0, "/population/cities": 0, "/population/filter/q": 0,
	} {
		t.Run(path, func(t *testing.T) {
			result := decode[struct {
				Error bool
				Msg   string
				Data  []json.RawMessage
			}](t, get(t, h, base+path, 200))
			if result.Error || result.Msg == "" || result.Data == nil || len(result.Data) != count {
				t.Errorf("got %d results, want %d", len(result.Data), count)
			}
		})
	}
}

func TestDetails(t *testing.T) {
	h := testAPI(t)
	for _, tc := range []struct{ path, expected string }{
		{"/iso/q?country=nigeria", `{"name":"Nigeria","Iso2":"NG","Iso3":"NGA"}`},
		{"/codes/q?country=Bahamas&iso2=US", `{"name":"United States","code":"US","dial_code":"+1"}`},
		{"/currency/q?iso2=AQ", `{"name":"Antarctica","currency":"","iso2":"AQ","iso3":"ATA"}`},
		{"/capital/q?iso2=VA", `{"name":"Vatican City State (Holy See)","capital":"Vatican City","iso2":"VA","iso3":"VAT"}`},
		{"/flag/unicode/q?iso2=ng", `{"name":"Nigeria","iso2":"NG","iso3":"NGA","unicodeFlag":"🇳🇬"}`},
		{"/flag/images/q?country=Nigeria", `{"name":"Nigeria","flag":"https://upload.wikimedia.org/wikipedia/commons/7/79/Flag_of_Nigeria.svg","iso2":"NG","iso3":"NGA"}`},
		{"/positions/q?iso2=CD", `{"name":"Congo, The Democratic Republic of the","iso2":"CD","long":25,"lat":"0"}`},
		{"/state/cities/q?country=Afghanistan&state=Badakhshan", `["Ashkāsham","Fayzabad","Jurm","Khandūd","Rāghistān","Wākhān"]`},
		{"/state/cities/q?country=Bahamas&state=Moore%27s%20Island", `[]`},
		{"/cities/q?country=Antarctica", `[]`},
		{"/cities/q?country=South%20Sudan", `["Yirol"]`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			result := decode[response](t, get(t, h, base+tc.path, 200))
			if result.Error || result.Message == "" || !reflect.DeepEqual(result.Data, decode[any](t, []byte(tc.expected))) {
				t.Errorf("unexpected response %v", result)
			}
		})
	}
}

func TestFilteredResults(t *testing.T) {
	h := testAPI(t)
	info := decode[struct{ Data []map[string]any }](t, get(t, h, base+"/info?returns=iso2,cities,states", 200))
	var bahamas map[string]any
	for _, row := range info.Data {
		if row["iso2"] == "BS" {
			bahamas = row
		}
	}
	if len(bahamas) != 4 || bahamas["name"] != "Bahamas" || bahamas["states"].([]any)[0].(map[string]any)["id"] == nil {
		t.Fatalf("wrong selected fields %v", bahamas)
	}
	if !slices.Contains(bahamas["cities"].([]any), any("Nassau")) {
		t.Error("missing Nassau")
	}
	states := get(t, h, base+"/states/q?iso2=BS", 200)
	if strings.Contains(string(states), `"id":`) {
		t.Error("unexpected state ID in /states response")
	}
	cities := decode[struct{ Data []string }](t, get(t, h, base+"/cities/q?iso2=US", 200))
	if !slices.Contains(cities.Data, "Austin") || len(cities.Data) != len(slices.Compact(slices.Sorted(slices.Values(cities.Data)))) {
		t.Error("missing Austin or duplicate city names")
	}
	coords := decode[struct{ Data []position }](t, get(t, h, base+"/positions/range/q?type=long&min=0&max=0", 200))
	if len(coords.Data) == 0 {
		t.Fatal("expected positions on the prime meridian")
	}
	for _, p := range coords.Data {
		if strings.Trim(string(p.Long), `"`) != "0" {
			t.Errorf("outside range: %s", p.Name)
		}
	}
	random := decode[struct{ Data code }](t, get(t, h, base+"/random", 200))
	if !slices.ContainsFunc(codes, func(c code) bool { return reflect.DeepEqual(c, random.Data) }) {
		t.Errorf("unknown random result: %v", random)
	}
}

func TestErrors(t *testing.T) {
	h := testAPI(t)
	for _, tc := range []struct {
		path   string
		status int
		msg    string
	}{
		{"/not-a-route", 404, "you seem to be lost"},
		{"/cities/q", 400, "missing param (country or iso2)"},
		{"/states/q?country=unknown", 404, "country not found"},
		{"/iso/q?iso2=US", 400, "missing param (country)"},
		{"/positions/q?country=unknown", 404, "Country not found"},
		{"/positions/range/q", 400, "missing param (type, min, max)"},
		{"/state/cities/q?country=Bahamas", 400, "missing param (state)"},
		{"/state/cities/q?country=Bahamas&state=Unknown", 404, "state not found"},
		{"/population/q?country=Nigeria", 404, "country data not found"},
		{"/population/q", 400, "missing param (country or iso3)"},
		{"/population/cities/q", 400, "missing param (city)"},
		{"/population/cities/q?city=Lagos", 404, "city data not found"},
		{"/population/cities/filter/q", 404, "No results found"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got := decode[map[string]any](t, get(t, h, base+tc.path, tc.status))
			if len(got) != 2 || got["error"] != true || got["msg"] != tc.msg {
				t.Errorf("unexpected error %v", got)
			}
		})
	}
}

func TestDocumentedRoutes(t *testing.T) {
	h := testAPI(t)
	doc := decode[struct {
		Paths map[string]map[string]json.RawMessage
	}](t, get(t, h, "/openapi.json", 200))
	var gets, posts int
	for path, methods := range doc.Paths {
		if methods["get"] != nil {
			gets++
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", base+path, nil))
			if w.Code >= 500 || !json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), "you seem to be lost") {
				t.Errorf("missing GET %s", path)
			}
		}
		if methods["post"] != nil {
			posts++
			r := httptest.NewRequest("POST", base+path, strings.NewReader(`{"country":"A & B"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			target, err := url.Parse(w.Header().Get("Location"))
			if err != nil || w.Code != 301 || target.Path != base+path+"/q" || target.Query().Get("country") != "A & B" || doc.Paths[path+"/q"]["get"] == nil {
				t.Errorf("bad redirect on POST %s", path)
			}
		}
	}
	if gets != 28 || posts != 15 {
		t.Errorf("expected 28 GET and 15 POST routes, got %d and %d", gets, posts)
	}
}
