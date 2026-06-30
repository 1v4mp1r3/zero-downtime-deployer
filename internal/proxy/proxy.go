package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/1v4mp1r3/zero-downtime-deployer/internal/deploy"
)

type Handler struct {
	Store      deploy.FileStore
	StatusPath string
}

func NewHandler(store deploy.FileStore, statusPath string) http.Handler {
	if statusPath == "" {
		statusPath = "/__zdd/status"
	}
	return &Handler{Store: store, StatusPath: statusPath}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == h.StatusPath {
		h.writeStatus(w)
		return
	}
	state, err := h.Store.Load()
	if err != nil {
		http.Error(w, fmt.Sprintf("load state: %v", err), http.StatusInternalServerError)
		return
	}
	slot, err := state.ActiveSlot()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	target, err := url.Parse(slot.URL)
	if err != nil {
		http.Error(w, fmt.Sprintf("parse active slot url: %v", err), http.StatusBadGateway)
		return
	}
	r.Header.Set("X-ZDD-Active-Slot", string(slot.Color))
	r.Header.Set("X-ZDD-Active-Version", slot.Version)
	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = target.Host
		req.Header.Set("X-ZDD-Forwarded-Slot", string(slot.Color))
		req.Header.Set("X-ZDD-Forwarded-Version", slot.Version)
	}
	proxy.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, proxyErr error) {
		http.Error(rw, fmt.Sprintf("proxy to %s failed: %v", slot.Color, proxyErr), http.StatusBadGateway)
	}
	proxy.ServeHTTP(w, r)
}

func (h *Handler) writeStatus(w http.ResponseWriter) {
	state, err := h.Store.Load()
	if err != nil {
		http.Error(w, fmt.Sprintf("load state: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(state)
}
