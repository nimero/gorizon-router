package router

import (
	"fmt"
	"net/http"
	"strconv"
)

func (s *Server) diagnosticDefaults(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.disabledDiagnostics && clientAPIPath(r.URL.Path) {
			w.Header().Set("X-Gorizon-Attempts", "0")
			w.Header().Set("X-Gorizon-Cache", "miss")
			w.Header().Set("X-Gorizon-Cost", "0.000000")
		}
		next.ServeHTTP(w, r)
	})
}

// prepareDiagnostics sets the headers that must exist before WriteHeader.
func (s *Server) prepareDiagnostics(w http.ResponseWriter, d *delivery, attempts int, cache string, stream bool) {
	if s.disabledDiagnostics {
		return
	}
	if d != nil {
		w.Header().Set("X-Gorizon-Provider", d.provider.Name)
		w.Header().Set("X-Gorizon-Key-Id", strconv.FormatInt(d.key.ID, 10))
	}
	w.Header().Set("X-Gorizon-Attempts", strconv.Itoa(attempts))
	w.Header().Set("X-Gorizon-Cache", cache)
	if stream {
		w.Header().Del("X-Gorizon-Cost")
		w.Header().Add("Trailer", "X-Gorizon-Cost")
		if d != nil {
			d.resp.ContentLength = -1
			d.resp.Header.Del("Content-Length")
		}
	}
}

func (s *Server) setDispatchDiagnostics(w http.ResponseWriter, attempts int) {
	if s.disabledDiagnostics {
		return
	}
	w.Header().Set("X-Gorizon-Attempts", strconv.Itoa(attempts))
	w.Header().Set("X-Gorizon-Cache", "miss")
}

// diagnosticCost writes the cost header for a non-stream response or the
// declared trailer for a stream. Both must be called before WriteHeader for
// the non-stream form, and after the last byte for the trailer form.
func (s *Server) diagnosticCost(w http.ResponseWriter, d *delivery, prompt, completion int64, stream bool) {
	if s.disabledDiagnostics {
		return
	}
	cost := 0.0
	if d != nil {
		cost = s.cost(d.model, prompt, completion)
	}
	w.Header().Set("X-Gorizon-Cost", fmt.Sprintf("%.6f", cost))
}

func cacheStatusFor(eligible, hit bool) string {
	if hit {
		return "hit"
	}
	return "miss"
}
