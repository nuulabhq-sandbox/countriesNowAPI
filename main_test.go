package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPortalStates(t *testing.T) {
	h, err := newHandler()
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", base+"/states", strings.NewReader(`{"country":"Bahamas"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 301 || w.Header().Get("Location") != base+"/states/q?country=Bahamas" {
		t.Fatalf("unexpected redirect %d %s", w.Code, w.Header())
	}
	result := httptest.NewRecorder()
	h.ServeHTTP(result, httptest.NewRequest(http.MethodGet, w.Header().Get("Location"), nil))
	for _, place := range []string{"New Providence", "Moore's Island"} {
		if result.Code != 200 || !strings.Contains(result.Body.String(), place) {
			t.Errorf("Missing %s in %s", place, result.Body.String())
		}
	}
}
