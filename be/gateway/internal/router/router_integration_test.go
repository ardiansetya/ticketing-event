package router_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"tiketku/gateway/internal/config"
	"tiketku/gateway/internal/controller"
	"tiketku/gateway/internal/router"
	"tiketku/gateway/internal/service"
	"tiketku/pkg/httpx"
	"tiketku/pkg/jwtx"
	"tiketku/pkg/testkit"
)

const secret = "test-secret"

func token(t *testing.T, role string) string {
	s, err := jwtx.Sign([]byte(secret), jwtx.Access, "", "user-"+role, role+"@x.test", role)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestGateway(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// One fake upstream for every service: echoes the identity it received; /orders/:id walks RESERVED -> PAID.
	var orderCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/orders/") && r.Method == http.MethodGet {
			if r.Header.Get(httpx.HeaderUserID) != "user-buyer" {
				http.NotFound(w, r)
				return
			}
			status := "RESERVED"
			if orderCalls.Add(1) > 1 {
				status = "PAID"
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "o1", "status": status})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"path": r.URL.Path, "user": r.Header.Get(httpx.HeaderUserID), "role": r.Header.Get(httpx.HeaderUserRole),
		})
	}))
	defer upstream.Close()

	rdb := redis.NewClient(&redis.Options{Addr: testkit.Redis(t)})
	defer rdb.Close()
	cfg := config.Config{JWTSecret: secret, AuthURL: upstream.URL, EventURL: upstream.URL, OrderURL: upstream.URL,
		PaymentURL: upstream.URL, AnalyticsURL: upstream.URL, CORSOrigin: "http://localhost:3000", OrderRateLimit: 3}
	hub := service.NewHub()
	srv := httptest.NewServer(router.New(cfg, testkit.Log(), rdb, controller.NewStreamController(upstream.URL, hub, testkit.Log())))
	defer srv.Close()

	do := func(method, path, tok string, hdr map[string]string) (*http.Response, map[string]string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body := map[string]string{}
		_ = json.NewDecoder(res.Body).Decode(&body)
		return res, body
	}

	t.Run("public routes proxy without identity, spoofed headers are stripped", func(t *testing.T) {
		res, body := do("GET", "/api/events", "", map[string]string{httpx.HeaderUserID: "forged", httpx.HeaderUserRole: "organizer"})
		if res.StatusCode != 200 || body["path"] != "/events" || body["user"] != "" || body["role"] != "" {
			t.Fatalf("got %d %v", res.StatusCode, body)
		}
	})

	t.Run("auth and roles", func(t *testing.T) {
		if res, _ := do("GET", "/api/orders", "", nil); res.StatusCode != 401 {
			t.Fatalf("no token: %d", res.StatusCode)
		}
		if res, _ := do("GET", "/api/orders", "garbage", nil); res.StatusCode != 401 {
			t.Fatalf("bad token: %d", res.StatusCode)
		}
		if res, _ := do("POST", "/api/events", token(t, "buyer"), nil); res.StatusCode != 403 {
			t.Fatalf("buyer creating event: %d", res.StatusCode)
		}
		res, body := do("POST", "/api/events", token(t, "organizer"), nil)
		if res.StatusCode != 200 || body["user"] != "user-organizer" || body["role"] != "organizer" {
			t.Fatalf("organizer: %d %v", res.StatusCode, body)
		}
		for _, m := range []string{"PUT", "DELETE"} {
			if res, _ := do(m, "/api/events/e1", token(t, "buyer"), nil); res.StatusCode != 403 {
				t.Fatalf("buyer %s event: %d", m, res.StatusCode)
			}
			if res, body := do(m, "/api/events/e1", token(t, "organizer"), nil); res.StatusCode != 200 || body["path"] != "/events/e1" {
				t.Fatalf("organizer %s event: %d %v", m, res.StatusCode, body)
			}
		}
		if res, body := do("GET", "/api/organizer/stats/e1", token(t, "organizer"), nil); res.StatusCode != 200 || body["path"] != "/organizer/stats/e1" {
			t.Fatalf("stats proxied to analytics: %d %v", res.StatusCode, body)
		}
	})

	t.Run("rate limit on POST /orders", func(t *testing.T) {
		codes := map[int]int{}
		for range 6 {
			res, _ := do("POST", "/api/orders", token(t, "buyer"), map[string]string{"Idempotency-Key": "k"})
			codes[res.StatusCode]++
		}
		if codes[200] != 3 || codes[429] != 3 { // limit 3/s in this test
			t.Fatalf("status codes %v", codes)
		}
	})

	t.Run("cors preflight", func(t *testing.T) {
		res, _ := do("OPTIONS", "/api/orders", "", map[string]string{"Origin": "http://localhost:3000"})
		if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" ||
			res.Header.Get("Access-Control-Allow-Credentials") != "true" ||
			!strings.Contains(res.Header.Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
			t.Fatalf("preflight: %d %v", res.StatusCode, res.Header)
		}
	})

	t.Run("sse streams snapshot then the change and closes at a terminal status", func(t *testing.T) {
		if res, _ := do("GET", "/api/stream/orders/o1", token(t, "organizer"), nil); res.StatusCode != 403 {
			t.Fatalf("organizer on buyer stream: %d", res.StatusCode)
		}
		req, _ := http.NewRequest("GET", srv.URL+"/api/stream/orders/o1", nil)
		req.Header.Set("Authorization", "Bearer "+token(t, "buyer"))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
			t.Fatalf("content type %q", ct)
		}
		go func() { time.Sleep(200 * time.Millisecond); hub.Notify("o1") }()
		var statuses []string
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() { // ends when the gateway closes the stream after PAID
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				var o struct{ Status string }
				_ = json.Unmarshal([]byte(data), &o)
				statuses = append(statuses, o.Status)
			}
		}
		if strings.Join(statuses, ",") != "RESERVED,PAID" {
			t.Fatalf("streamed %v", statuses)
		}
	})
}
