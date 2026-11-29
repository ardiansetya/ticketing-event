package controller

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// Proxy forwards the request to target with the /api prefix removed.
func Proxy(target string, log *slog.Logger) gin.HandlerFunc {
	u, err := url.Parse(target)
	if err != nil {
		panic("invalid upstream url " + target)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 256 // default 2 forces a new upstream connection per request under load
	rp := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u)
			pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, "/api")
			pr.Out.URL.RawPath = ""
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.ErrorContext(r.Context(), "upstream unavailable", "upstream", target, "err", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":{"code":"UPSTREAM_UNAVAILABLE","message":"Layanan sedang tidak tersedia, coba lagi"}}`))
		},
	}
	return func(c *gin.Context) { rp.ServeHTTP(c.Writer, c.Request) }
}
