package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPreflightAndCache(t *testing.T) {
	h := testAPI(t)
	path := base + "/states/q?iso2=US"
	preflight := httptest.NewRecorder()
	h.ServeHTTP(preflight, httptest.NewRequest("OPTIONS", path, nil))
	if preflight.Code != 200 || preflight.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(preflight.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatal(preflight.Header())
	}
	first := httptest.NewRecorder()
	h.ServeHTTP(first, httptest.NewRequest("GET", path, nil))
	tag := first.Header().Get("ETag")
	if tag == "" || first.Header().Get("Cache-Control") != "max-age=86400" {
		t.Fatal(first.Header())
	}
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("If-None-Match", "W/"+tag)
	cached := httptest.NewRecorder()
	h.ServeHTTP(cached, r)
	if cached.Code != 304 || cached.Body.Len() != 0 {
		t.Errorf("unexpected cache response %d", cached.Code)
	}
}

func TestPostInputs(t *testing.T) {
	h := testAPI(t)
	for _, tc := range []struct {
		content, body string
		status        int
		location      string
	}{
		{"application/x-www-form-urlencoded", "country=United+States", 301, "/states/q?country=United%20States"},
		{"application/json", `{"country":"A & B"}`, 301, "/states/q?country=A%20%26%20B"},
		{"application/json", `{"country":`, 400, ""},
		{"application/json", `{"country":"` + strings.Repeat("a", 101<<10) + `"}`, 413, ""},
	} {
		r := httptest.NewRequest("POST", base+"/states", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.content)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || strings.TrimPrefix(w.Header().Get("Location"), base) != tc.location {
			t.Errorf("got %d %v", w.Code, w.Header())
		}
	}
}

func TestClientLimits(t *testing.T) {
	t.Setenv("RAILWAY_ENVIRONMENT_ID", "test")
	h := testAPI(t)
	call := func(ip string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", base+"/iso/q?country=Bahamas", nil)
		r.Header.Set("X-Forwarded-For", "192.0.2.11, "+ip)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for i := 0; i < 400; i++ {
		if call("192.0.2.1").Code != 200 {
			t.Fatalf("rate limited at %d", i)
		}
	}
	w := call("192.0.2.1")
	if w.Code != 429 || w.Header().Get("Retry-After") == "" || w.Header().Get("RateLimit-Remaining") != "0" {
		t.Errorf("limit response %d %v", w.Code, w.Header())
	}
	if call("192.0.2.2").Code != 200 {
		t.Fatal("unrelated client rate limited")
	}
	get(t, h, "/up", 200)
	var l rateLimiter
	now := time.Now()
	l.take("ip", now)
	if left, seconds := l.take("ip", now.Add(2*time.Minute)); left != 399 || seconds != 120 {
		t.Error("window did not reset")
	}
}

func TestRootAndDocs(t *testing.T) {
	h := testAPI(t)
	for path, content := range map[string]string{
		"/": "CountriesNow", "/up": "200", "/swagger-docs/": "openapi.json",
		"/swagger-docs/swagger-ui.css": "swagger-ui", "/swagger-docs/swagger-ui-bundle.js": "SwaggerUIBundle",
		"/stylesheets/style.css": "countryNow",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 || len(w.Body.Bytes()) == 0 || path != "/up" && !strings.Contains(w.Body.String(), content) {
			t.Errorf("bad asset %s: %d", path, w.Code)
		}
	}
}

func TestPostCompatibility(t *testing.T) {
	h := testAPI(t)
	for _, tc := range []struct {
		name, content, body string
		status              int
		query               string
	}{
		{"mixed case JSON", "Application/JSON; charset=UTF-8", `{"country":"Bahamas"}`, 301, "country=Bahamas"},
		{"mixed case form", "Application/X-Www-Form-Urlencoded", "country=Bahamas", 301, "country=Bahamas"},
		{"oversized form", "application/x-www-form-urlencoded", "country=" + strings.Repeat("x", 101<<10), 413, ""},
		{"large number", "application/json", `{"gt":1000000}`, 301, "gt=1000000"},
		{"empty chunked body", "application/json", "", 301, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", base+"/states", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", tc.content)
			if tc.body == "" {
				r.ContentLength = -1
				r.TransferEncoding = []string{"chunked"}
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || (tc.status == 301 && w.Header().Get("Location") != base+"/states/q?"+tc.query) {
				t.Errorf("got %d, location %.100s", w.Code, w.Header().Get("Location"))
			}
		})
	}
}
