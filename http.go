package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/web"
)

type response struct {
	Error   bool   `json:"error"`
	Message string `json:"msg"`
	Data    any    `json:"data,omitzero"`
}

func success(message string, data any) *web.Response {
	return web.JSON(response{Message: message, Data: data})
}

func failure(status int, message string) *web.Response {
	return web.JSON(response{Error: true, Message: message}).WithStatus(status)
}

func redirectQuery(r *web.Request) *web.Response {
	params := url.Values{}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case media == "application/x-www-form-urlencoded":
		if err := r.ParseForm(); err != nil {
			return failure(400, "invalid payload format")
		}
		params = r.PostForm
	case media == "application/json" || strings.HasSuffix(media, "+json"):
		var body map[string]any
		decoder := json.NewDecoder(r.Body)
		decoder.UseNumber()
		if err := decoder.Decode(&body); err != nil && err != io.EOF {
			return failure(400, "invalid payload format")
		}
		for key, value := range body {
			switch value.(type) {
			case string, json.Number, bool:
				params.Set(key, fmt.Sprint(value))
			case nil:
				params.Set(key, "null")
			default:
				return failure(400, "invalid payload format")
			}
		}
	}
	location := r.URL.EscapedPath() + "/q?" + strings.ReplaceAll(params.Encode(), "+", "%20")
	return web.Text("Moved Permanently. Redirecting to "+location).
		WithStatus(http.StatusMovedPermanently).WithHeader("Location", location).
		WithHeader("Cache-Control", "no-cache, no-store, must-revalidate")
}

func cors(r *web.Request, next web.Next) *web.Response {
	var res *web.Response
	if r.Method == http.MethodOptions {
		res = web.JSON(struct{}{}).WithHeader("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, HEAD")
	} else {
		res = next(r)
	}
	return res.WithHeader("Access-Control-Allow-Origin", "*").WithHeader("Access-Control-Allow-Headers", "*")
}

func cacheHeaders(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if (r.Method != "GET" && r.Method != "HEAD") || res.Status != 200 || !strings.HasPrefix(r.URL.Path, base) {
		return res
	}
	etag := fmt.Sprintf(`"%x"`, sha256.Sum256(res.Body))
	res.WithHeader("ETag", etag).WithHeader("Cache-Control", "max-age=86400")
	for candidate := range strings.SplitSeq(r.Header.Get("If-None-Match"), ",") {
		tag := strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if tag == "*" || tag == etag {
			res.Status = http.StatusNotModified
			res.Body = nil
			break
		}
	}
	return res
}

const (
	requestLimit = 400
	window       = 2 * time.Minute
)

type rateLimiter struct {
	mu     sync.Mutex
	reset  time.Time
	counts map[string]int
}

func (l *rateLimiter) take(ip string, now time.Time) (remaining int, seconds int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.reset) {
		l.counts = make(map[string]int)
		l.reset = now.Add(window)
	}
	l.counts[ip]++
	return requestLimit - l.counts[ip], int(math.Ceil(l.reset.Sub(now).Seconds()))
}

func (l *rateLimiter) Handle(r *web.Request, next web.Next) *web.Response {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return next(r)
	}
	remaining, seconds := l.take(r.IP(), time.Now())
	var res *web.Response
	if remaining < 0 {
		res = web.JSON(response{Error: true, Message: "Too many requests. Please try again later.", Data: []string{}}).
			WithStatus(429).WithHeader("Retry-After", strconv.Itoa(seconds))
	} else {
		res = next(r)
	}
	return res.WithHeader("RateLimit-Limit", strconv.Itoa(requestLimit)).
		WithHeader("RateLimit-Remaining", strconv.Itoa(max(0, remaining))).
		WithHeader("RateLimit-Reset", strconv.Itoa(seconds))
}
