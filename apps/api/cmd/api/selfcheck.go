package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// Version is stamped at build time with -ldflags "-X main.Version=...".
var Version = "dev"

// runSelfCheckIfRequested handles the CLI flags the container healthcheck uses,
// exiting the process when one is given.
//
// The runtime image is distroless — no shell, no curl, no wget — so the only
// thing available to probe the server is the binary itself. It must therefore
// recognise these flags *before* main does any real work; otherwise invoking it
// boots a second full API instance, which then fails to bind the port and exits
// non-zero. That is exactly what made the container report unhealthy: every 30
// seconds it started another API, opened database and Redis connections, and
// died on "address already in use".
func runSelfCheckIfRequested() {
	if len(os.Args) < 2 {
		return
	}
	switch os.Args[1] {
	case "-version", "--version", "version":
		fmt.Println(Version)
		os.Exit(0)
	case "-healthcheck", "--healthcheck", "healthcheck":
		if err := probeHealth(); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
}

// probeHealth asks the already-running server whether it is alive. It talks to
// the loopback interface inside the container, so it never leaves the netns.
func probeHealth() error {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return nil
}
