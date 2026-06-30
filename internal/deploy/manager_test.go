package deploy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestDeploySwitchesAfterHealthyGate(t *testing.T) {
	store := testStore(t)
	blue := testServer(http.StatusOK)
	defer blue.Close()
	green := testServer(http.StatusOK)
	defer green.Close()
	seedState(t, store, ColorBlue, "v1", blue.URL)

	result, err := Manager{Store: store, Checker: HTTPHealthChecker{}}.Deploy(context.Background(), Slot{
		Color:   ColorGreen,
		Version: "v2",
		URL:     green.URL,
	}, DeployOptions{Attempts: 1, PostSwitchAttempts: 1})
	if err != nil {
		t.Fatalf("deploy failed: %v", err)
	}
	if !result.Switched || result.RolledBack {
		t.Fatalf("unexpected result: %+v", result)
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if state.Active != ColorGreen || state.Previous != ColorBlue {
		t.Fatalf("unexpected state: %+v", state)
	}
}

func TestDeployRejectsFailingPrecheck(t *testing.T) {
	store := testStore(t)
	blue := testServer(http.StatusOK)
	defer blue.Close()
	bad := testServer(http.StatusServiceUnavailable)
	defer bad.Close()
	seedState(t, store, ColorBlue, "v1", blue.URL)

	_, err := Manager{Store: store, Checker: HTTPHealthChecker{}}.Deploy(context.Background(), Slot{
		Color:   ColorGreen,
		Version: "bad",
		URL:     bad.URL,
	}, DeployOptions{Attempts: 1})
	if err == nil {
		t.Fatal("expected deploy to fail")
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if state.Active != ColorBlue {
		t.Fatalf("active slot changed after failed precheck: %+v", state)
	}
}

func TestDeployRollsBackAfterPostSwitchFailure(t *testing.T) {
	store := testStore(t)
	green := testServer(http.StatusOK)
	defer green.Close()

	var healthHits int
	flaky := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			healthHits++
			if healthHits > 1 {
				http.Error(w, "broken", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer flaky.Close()
	seedState(t, store, ColorGreen, "v2", green.URL)

	result, err := Manager{Store: store, Checker: HTTPHealthChecker{}}.Deploy(context.Background(), Slot{
		Color:   ColorBlue,
		Version: "v3-broken",
		URL:     flaky.URL,
	}, DeployOptions{Attempts: 1, PostSwitchAttempts: 1})
	if err == nil {
		t.Fatal("expected post-switch failure")
	}
	if result == nil || !result.RolledBack {
		t.Fatalf("expected rollback result, got %+v", result)
	}
	state, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if state.Active != ColorGreen {
		t.Fatalf("expected rollback to green, got %+v", state)
	}
	if state.Slots[ColorBlue].Healthy {
		t.Fatalf("broken slot should be marked unhealthy: %+v", state.Slots[ColorBlue])
	}
}

func TestManualRollbackSwapsActiveAndPrevious(t *testing.T) {
	store := testStore(t)
	blue := testServer(http.StatusOK)
	defer blue.Close()
	green := testServer(http.StatusOK)
	defer green.Close()
	state := &State{
		Active:   ColorGreen,
		Previous: ColorBlue,
		Slots: map[Color]Slot{
			ColorBlue:  {Color: ColorBlue, Version: "v1", URL: blue.URL, Healthy: true},
			ColorGreen: {Color: ColorGreen, Version: "v2", URL: green.URL, Healthy: true},
		},
	}
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}

	result, err := Manager{Store: store}.Rollback(context.Background())
	if err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if result.Active != ColorBlue || result.Previous != ColorGreen {
		t.Fatalf("unexpected rollback result: %+v", result)
	}
}

func testStore(t *testing.T) FileStore {
	t.Helper()
	return FileStore{Path: filepath.Join(t.TempDir(), "state.json")}
}

func seedState(t *testing.T, store FileStore, color Color, version, url string) {
	t.Helper()
	if err := store.Save(NewState(Slot{
		Color:   color,
		Version: version,
		URL:     url,
		Healthy: true,
	}, time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
}

func testServer(healthStatus int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(healthStatus)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
}
