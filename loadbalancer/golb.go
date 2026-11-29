package main

import (
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"sync"
	"time"
)

type backend struct {
	addr    string
	proxy   *httputil.ReverseProxy
	healthy bool // guarded by the balancer's mutex
}

type balancer struct {
	mu       sync.Mutex
	backends []*backend
	next     int
}

func newBalancer(addrs ...string) *balancer {
	b := &balancer{}
	for _, addr := range addrs {
		server := &backend{addr: addr, healthy: true}
		server.proxy = &httputil.ReverseProxy{
			Director: func(r *http.Request) {
				r.URL.Scheme = "http"
				r.URL.Host = server.addr
				r.Host = server.addr
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				if r.Context().Err() == nil {
					b.setHealthy(server, false)
					log.Printf("Forwarding to %s failed: %v", server.addr, err)
				}
				http.Error(w, "Error forwarding request to backend server", http.StatusBadGateway)
			},
		}
		b.backends = append(b.backends, server)
	}
	return b
}

func (b *balancer) setHealthy(server *backend, healthy bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	server.healthy = healthy
}

func (b *balancer) nextBackend() *backend {
	b.mu.Lock()
	defer b.mu.Unlock()
	for range b.backends {
		server := b.backends[b.next]
		b.next = (b.next + 1) % len(b.backends)
		if server.healthy {
			return server
		}
	}
	return nil
}

func (b *balancer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	server := b.nextBackend()
	if server == nil {
		http.Error(w, "No healthy backend servers available", http.StatusServiceUnavailable)
		return
	}
	server.proxy.ServeHTTP(w, r)
}

func probe(client *http.Client, addr string) bool {
	resp, err := client.Get("http://" + addr + "/hc")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	// Drain small health responses so the transport can reuse the connection.
	_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return err == nil && resp.StatusCode >= 200 && resp.StatusCode < 300
}

func (b *balancer) monitor(client *http.Client, server *backend) {
	for {
		b.setHealthy(server, probe(client, server.addr))
		time.Sleep(10 * time.Second)
	}
}

func main() {
	b := newBalancer("localhost:8080", "localhost:8081")
	client := &http.Client{
		Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for _, server := range b.backends {
		go b.monitor(client, server)
	}
	log.Println("Load balancer listening on :80")
	log.Fatal(http.ListenAndServe(":80", b))
}
