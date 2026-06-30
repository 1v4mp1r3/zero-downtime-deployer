package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/1v4mp1r3/zero-downtime-deployer/internal/deploy"
)

func TestProxyRoutesToCurrentActiveSlot(t *testing.T) {
	blue := namedServer("v1")
	defer blue.Close()
	green := namedServer("v2")
	defer green.Close()
	store := deploy.FileStore{Path: filepath.Join(t.TempDir(), "state.json")}
	if err := store.Save(deploy.NewState(deploy.Slot{
		Color:   deploy.ColorBlue,
		Version: "v1",
		URL:     blue.URL,
		Healthy: true,
	}, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	proxyServer := httptest.NewServer(NewHandler(store, "/__zdd/status"))
	defer proxyServer.Close()

	if got := fetchVersion(t, proxyServer.URL); got != "v1" {
		t.Fatalf("expected v1, got %q", got)
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	state.Active = deploy.ColorGreen
	state.Previous = deploy.ColorBlue
	state.SetSlot(deploy.Slot{Color: deploy.ColorGreen, Version: "v2", URL: green.URL, Healthy: true})
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	if got := fetchVersion(t, proxyServer.URL); got != "v2" {
		t.Fatalf("expected v2, got %q", got)
	}
}

func namedServer(version string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"version": version})
	}))
}

func fetchVersion(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body["version"]
}
