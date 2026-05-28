package fishbowl

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// NewRESTProxy returns a reverse proxy that forwards /fishbowl/rest/<path> to
// <baseURL>/api/<path>, preserving method/headers/body. It strips the agent
// token before forwarding. Hop-by-hop headers are handled by ReverseProxy.
func NewRESTProxy(baseURL string) (*httputil.ReverseProxy, error) {
	target, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	orig := proxy.Director
	proxy.Director = func(r *http.Request) {
		orig(r)
		rest := strings.TrimPrefix(r.URL.Path, "/fishbowl/rest")
		if !strings.HasPrefix(rest, "/") {
			rest = "/" + rest
		}
		r.URL.Path = "/api" + rest
		r.Host = target.Host
		r.Header.Del("X-Agent-Token")
	}
	return proxy, nil
}
