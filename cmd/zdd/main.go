package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/1v4mp1r3/zero-downtime-deployer/internal/deploy"
	"github.com/1v4mp1r3/zero-downtime-deployer/internal/proxy"
	"github.com/1v4mp1r3/zero-downtime-deployer/internal/sample"
)

var Version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "deploy":
		return deployCmd(args[1:])
	case "rollback":
		return rollbackCmd(args[1:])
	case "status":
		return statusCmd(args[1:])
	case "proxy":
		return proxyCmd(args[1:])
	case "sample":
		return sampleCmd(args[1:])
	case "demo":
		return demoCmd(args[1:])
	case "version":
		fmt.Println(Version)
		return 0
	case "help", "-h", "--help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		return 2
	}
}

func deployCmd(args []string) int {
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	statePath := fs.String("state", "state.json", "path to deployment state")
	eventsPath := fs.String("events", "events.ndjson", "path to JSONL deployment events")
	colorRaw := fs.String("color", "", "candidate slot color: blue or green")
	version := fs.String("version", "", "candidate version label")
	candidateURL := fs.String("url", "", "candidate base URL")
	healthPath := fs.String("health-path", "/health", "health endpoint path")
	attempts := fs.Int("attempts", 5, "pre-switch health attempts")
	interval := fs.Duration("interval", 500*time.Millisecond, "delay between pre-switch attempts")
	postChecks := fs.Int("post-checks", 1, "post-switch health checks before accepting deployment")
	postInterval := fs.Duration("post-interval", 500*time.Millisecond, "delay between post-switch checks")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	color, err := deploy.ParseColor(*colorRaw)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	manager := manager(*statePath, *eventsPath)
	result, err := manager.Deploy(context.Background(), deploy.Slot{
		Color:   color,
		Version: *version,
		URL:     *candidateURL,
	}, deploy.DeployOptions{
		HealthPath:         *healthPath,
		Attempts:           *attempts,
		Interval:           *interval,
		PostSwitchAttempts: *postChecks,
		PostSwitchInterval: *postInterval,
	})
	printJSON(result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "deploy failed: %v\n", err)
		return 1
	}
	return 0
}

func rollbackCmd(args []string) int {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	statePath := fs.String("state", "state.json", "path to deployment state")
	eventsPath := fs.String("events", "events.ndjson", "path to JSONL deployment events")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	result, err := manager(*statePath, *eventsPath).Rollback(context.Background())
	printJSON(result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "rollback failed: %v\n", err)
		return 1
	}
	return 0
}

func statusCmd(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	statePath := fs.String("state", "state.json", "path to deployment state")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	state, err := deploy.FileStore{Path: *statePath}.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "status failed: %v\n", err)
		return 1
	}
	printJSON(state)
	return 0
}

func proxyCmd(args []string) int {
	fs := flag.NewFlagSet("proxy", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	statePath := fs.String("state", "state.json", "path to deployment state")
	listen := fs.String("listen", "127.0.0.1:8080", "proxy listen address")
	statusPath := fs.String("status-path", "/__zdd/status", "status endpoint")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	server := &http.Server{
		Addr:              *listen,
		Handler:           proxy.NewHandler(deploy.FileStore{Path: *statePath}, *statusPath),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Fprintf(os.Stderr, "zdd proxy listening on http://%s\n", *listen)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "proxy failed: %v\n", err)
		return 1
	}
	return 0
}

func sampleCmd(args []string) int {
	fs := flag.NewFlagSet("sample", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	listen := fs.String("listen", "127.0.0.1:9001", "sample app listen address")
	version := fs.String("version", "v1", "sample app version")
	name := fs.String("name", "sample", "sample app name")
	failHealth := fs.Bool("fail-health", false, "always return 503 from /health")
	failAfter := fs.Int64("fail-after", 0, "return 503 from /health after N successful checks")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	fmt.Fprintf(os.Stderr, "sample %s listening on http://%s\n", *version, *listen)
	if err := sample.ListenAndServe(*listen, sample.Options{
		Name:       *name,
		Version:    *version,
		FailHealth: *failHealth,
		FailAfter:  *failAfter,
	}); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "sample failed: %v\n", err)
		return 1
	}
	return 0
}

func demoCmd(args []string) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	keep := fs.Bool("keep", false, "keep demo state and event files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	tmp, err := os.MkdirTemp("", "zdd-demo-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
		return 1
	}
	if !*keep {
		defer os.RemoveAll(tmp)
	}
	statePath := filepath.Join(tmp, "state.json")
	eventsPath := filepath.Join(tmp, "events.ndjson")

	blueV1 := httptest.NewServer(sample.Handler(sample.Options{Name: "blue", Version: "v1"}))
	defer blueV1.Close()
	greenV2 := httptest.NewServer(sample.Handler(sample.Options{Name: "green", Version: "v2"}))
	defer greenV2.Close()
	blueV3Broken := httptest.NewServer(sample.Handler(sample.Options{Name: "blue", Version: "v3-broken", FailAfter: 1}))
	defer blueV3Broken.Close()

	store := deploy.FileStore{Path: statePath}
	now := time.Now().UTC()
	if err := store.Save(deploy.NewState(deploy.Slot{
		Color:   deploy.ColorBlue,
		Version: "v1",
		URL:     blueV1.URL,
		Healthy: true,
	}, now)); err != nil {
		fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
		return 1
	}

	proxyServer := httptest.NewServer(proxy.NewHandler(store, "/__zdd/status"))
	defer proxyServer.Close()
	mgr := manager(statePath, eventsPath)

	fmt.Println("zero-downtime deploy demo")
	fmt.Printf("state: %s\n", statePath)
	fmt.Printf("proxy: %s\n", proxyServer.URL)
	fmt.Printf("initial: %s\n", mustFetch(proxyServer.URL))

	if _, err := mgr.Deploy(context.Background(), deploy.Slot{
		Color:   deploy.ColorGreen,
		Version: "v2",
		URL:     greenV2.URL,
	}, deploy.DeployOptions{Attempts: 3, PostSwitchAttempts: 1, HealthPath: "/health"}); err != nil {
		fmt.Fprintf(os.Stderr, "healthy deploy failed: %v\n", err)
		return 1
	}
	fmt.Printf("after v2 deploy: %s\n", mustFetch(proxyServer.URL))

	result, err := mgr.Deploy(context.Background(), deploy.Slot{
		Color:   deploy.ColorBlue,
		Version: "v3-broken",
		URL:     blueV3Broken.URL,
	}, deploy.DeployOptions{Attempts: 1, PostSwitchAttempts: 1, HealthPath: "/health"})
	if err == nil || result == nil || !result.RolledBack {
		fmt.Fprintln(os.Stderr, "expected failing health check to trigger rollback")
		return 1
	}
	fmt.Printf("rollback triggered: %v\n", err)
	fmt.Printf("after rollback: %s\n", mustFetch(proxyServer.URL))
	fmt.Printf("events: %s\n", eventsPath)
	if *keep {
		fmt.Println("demo files kept")
	}
	return 0
}

func manager(statePath, eventsPath string) deploy.Manager {
	return deploy.Manager{
		Store:   deploy.FileStore{Path: statePath},
		Checker: deploy.HTTPHealthChecker{Timeout: 2 * time.Second},
		Logger:  deploy.JSONLEventLogger{Path: eventsPath},
	}
}

func mustFetch(url string) string {
	resp, err := http.Get(url)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err.Error()
	}
	return string(body)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func usage() {
	fmt.Fprintln(os.Stderr, `zdd manages local blue-green deployments with health gates.

Usage:
  zdd deploy   --state state.json --color green --version v2 --url http://127.0.0.1:9002
  zdd rollback --state state.json
  zdd status   --state state.json
  zdd proxy    --state state.json --listen 127.0.0.1:8080
  zdd sample   --listen 127.0.0.1:9001 --version v1
  zdd demo
  zdd version`)
}
