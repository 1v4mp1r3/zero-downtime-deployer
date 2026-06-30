package sample

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerCanFailAfterSuccessfulHealthChecks(t *testing.T) {
	server := httptest.NewServer(Handler(Options{Version: "v3", FailAfter: 1}))
	defer server.Close()
	resp, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first health check status = %d", resp.StatusCode)
	}
	resp, err = http.Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second health check status = %d", resp.StatusCode)
	}
}
