package proxy_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/proxy"
)

// startOrigin runs a target server. Requests forwarded through a mini proxy
// arrive with the X-Gorizon-Via header the proxy added; the handler sends
// that header's value into via (buffered, non-blocking).
func startOrigin(t *testing.T, via chan<- string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if via != nil {
			if name := r.Header.Get("X-Gorizon-Via"); name != "" {
				select {
				case via <- name:
				default:
				}
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// startForwardProxy runs a minimal HTTP forward proxy for http:// targets
// (absolute-form requests, the shape http.Transport sends a proxy). It
// stamps every forwarded request so the origin can identify the path it
// travelled through.
func startForwardProxy(t *testing.T, name string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.IsAbs() {
			http.Error(w, "expected absolute-form request", http.StatusBadRequest)
			return
		}
		out, err := http.NewRequest(r.Method, r.URL.String(), r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		out.Header = r.Header.Clone()
		out.Header.Set("X-Gorizon-Via", name)
		resp, err := http.DefaultTransport.RoundTrip(out)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		for k, values := range resp.Header {
			for _, v := range values {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body)
	}))
	t.Cleanup(srv.Close)
	return "http://" + srv.Listener.Addr().String()
}

// closedAddr returns a local address that nothing listens on: the dial
// fails, which is exactly a dead proxy.
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return "http://" + addr
}

// startSocks5 runs a minimal SOCKS5 server (no auth, CONNECT only) that
// records the host:port it is asked to connect.
func startSocks5(t *testing.T, targets chan<- string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleSocksConn(conn, targets)
		}
	}()
	// One cleanup: close first, then wait, otherwise the wait deadlocks.
	t.Cleanup(func() {
		ln.Close()
		wg.Wait()
	})
	return "socks5://" + ln.Addr().String()
}

func handleSocksConn(conn net.Conn, targets chan<- string) {
	defer conn.Close()

	// Handshake: VER=0x05, one or more methods, answer "no auth" (0x00).
	var hdr [2]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, int(hdr[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
		return
	}

	// Request: VER CMD RSV ATYP + address.
	var req [4]byte
	if _, err := io.ReadFull(conn, req[:]); err != nil {
		return
	}
	if req[0] != 0x05 || req[1] != 0x01 { // CONNECT only
		conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0}) // unsupported
		return
	}
	host := ""
	switch req[3] {
	case 0x01: // IPv4
		var ip [4]byte
		if _, err := io.ReadFull(conn, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x03: // domain
		var ln [1]byte
		if _, err := io.ReadFull(conn, ln[:]); err != nil {
			return
		}
		name := make([]byte, int(ln[0]))
		if _, err := io.ReadFull(conn, name); err != nil {
			return
		}
		host = string(name)
	default:
		conn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	var port [2]byte
	if _, err := io.ReadFull(conn, port[:]); err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(port[0])<<8|int(port[1])))
	if targets != nil {
		select {
		case targets <- target:
		default:
		}
	}

	upstream, err := net.Dial("tcp", target)
	if err != nil {
		conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()
	conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); io.Copy(upstream, conn) }()
	go func() { defer wg.Done(); io.Copy(conn, upstream) }()
	wg.Wait()
}

func healthy(t *testing.T, state *proxy.State) {
	t.Helper()
	proxy.NewHealthChecker(state, time.Second).Check(t.Context())
}

func doGET(t *testing.T, state *proxy.State, origin string, route proxy.Route) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, origin, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	return state.RoundTrip(req.WithContext(proxy.WithRoute(t.Context(), route)))
}

func drain(t *testing.T, resp *http.Response) {
	t.Helper()
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}
