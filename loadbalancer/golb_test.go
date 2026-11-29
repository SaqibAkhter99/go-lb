package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSlowRequestDoesNotBlockNextBackend(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer fast.Close()
	proxy := httptest.NewServer(newBalancer(slow.Listener.Addr().String(), fast.Listener.Addr().String()))
	defer proxy.Close()
	defer close(release)
	client := &http.Client{Timeout: 3 * time.Second}
	done := make(chan error, 1)
	go func() {
		resp, err := client.Get(proxy.URL)
		if err == nil {
			resp.Body.Close()
		}
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("first request ended before reaching the slow backend: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("first request never reached the slow backend")
	}
	resp, err := client.Get(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("second request returned %s", resp.Status)
	}
}

func TestForwardRequestAndRelayRedirect(t *testing.T) {
	const uri = "/a%2Fb?filter=one&filter=two"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != uri {
			t.Errorf("unexpected request target %q on %q", r.RequestURI, r.Host)
		}
		w.Header().Set("Location", "/destination")
		w.WriteHeader(http.StatusFound)
	}))
	defer upstream.Close()
	w := httptest.NewRecorder()
	newBalancer(upstream.Listener.Addr().String()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, uri, nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/destination" {
		t.Fatalf("redirect returned %d with Location %q", w.Code, w.Header().Get("Location"))
	}
}

func TestHealthChangesAffectRouting(t *testing.T) {
	status := make(chan int, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hc" {
			t.Errorf("unexpected probe path %q", r.URL.Path)
			return
		}
		w.WriteHeader(<-status)
		io.WriteString(w, "probe response")
	}))
	defer upstream.Close()
	b := newBalancer(upstream.Listener.Addr().String())
	server := b.backends[0]
	for _, code := range []int{http.StatusServiceUnavailable, http.StatusOK} {
		status <- code
		b.setHealthy(server, probe(upstream.Client(), server.addr))
		if code == http.StatusOK {
			if b.nextBackend() != server {
				t.Fatal("recovered backend was skipped")
			}
		} else {
			w := httptest.NewRecorder()
			b.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("no healthy backends returned %d", w.Code)
			}
		}
	}
}

func TestProbeTimeout(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer upstream.Close()
	client := upstream.Client()
	client.Timeout = 100 * time.Millisecond
	if probe(client, upstream.Listener.Addr().String()) {
		t.Fatal("timed-out probe reported healthy")
	}
}

func TestForwardingFailureRemovesBackend(t *testing.T) {
	upstream := httptest.NewServer(http.NotFoundHandler())
	b := newBalancer(upstream.Listener.Addr().String())
	upstream.Close()
	for _, want := range []int{http.StatusBadGateway, http.StatusServiceUnavailable} {
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != want {
			t.Fatalf("got %d, want %d", w.Code, want)
		}
	}
}
