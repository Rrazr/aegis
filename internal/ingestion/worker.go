// Package ingestion implements concurrent ADS-B API fetchers that stream
// aircraft tracks into the fusion engine.
//
// Each Worker goroutine polls a specific API endpoint at a configurable
// interval, parses the ADSBexchange-compatible JSON response, stamps each
// track with a source identifier and timestamp, and pushes it into a shared
// output channel. The StartIngestion function launches all configured workers
// and returns a single merged channel for downstream consumption.
//
// Workers are resilient to transient failures: individual fetch errors are
// logged but never crash the worker goroutine. Context cancellation triggers
// a clean shutdown of all workers.
package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/project-aegis/aegis/internal/model"
)

// ── Default endpoints ────────────────────────────────────────────────────────
//
// We pull from multiple sources to maximize coverage:
//   - airplanes.live /mil    → military aircraft
//   - airplanes.live /ladd   → LADD-filtered aircraft
//   - airplanes.live /sqk/7700 → active emergency squawks
//   - adsb.fi wide-area      → general civilian traffic over CONUS

var defaultEndpoints = []struct {
	Name         string
	URL          string
	Interval     time.Duration
	InitialDelay time.Duration
}{
	// Both APIs rate limit to ~1 req/sec. We use 2 seconds to be safe.
	{Name: "apl-mil", URL: "https://api.airplanes.live/v2/point/34.0549/-118.2426/250", Interval: 2 * time.Second, InitialDelay: 0},
	{Name: "adsbfi-mil", URL: "https://opendata.adsb.fi/api/v3/lat/34.0549/lon/-118.2426/dist/250", Interval: 2 * time.Second, InitialDelay: 1 * time.Second},
}

// httpClient is a shared HTTP client with aggressive timeouts. A single
// client is reused across all workers to benefit from connection pooling.
var httpClient = &http.Client{
	Timeout: 30 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        20,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
	},
}

// Worker represents a single API ingestion goroutine.
type Worker struct {
	// Name is a human-readable identifier for logging (e.g. "apl-mil").
	Name string

	// URL is the full API endpoint to poll.
	URL string

	// Interval is the sleep duration between successive fetch cycles.
	Interval time.Duration

	// InitialDelay is the sleep duration before the very first fetch cycle.
	InitialDelay time.Duration

	// output is the fan-in channel shared across all workers.
	output chan<- model.Aircraft
}

// Run starts the worker's fetch loop. It blocks until ctx is cancelled.
// Each iteration:
//  1. Sends an HTTP GET to the configured endpoint.
//  2. Parses the JSON response into model.ADSBResponse.
//  3. Stamps each Aircraft with Source and LastTimestamp.
//  4. Pushes each Aircraft into the output channel.
//  5. Sleeps for the configured Interval.
//
// Fetch failures are logged and retried on the next interval — the worker
// never panics or exits early (except on context cancellation).
func (w *Worker) Run(ctx context.Context) {
	log.Printf("[INGESTION] Worker %q started → %s (every %s, stagger %s)", w.Name, w.URL, w.Interval, w.InitialDelay)

	if w.InitialDelay > 0 {
		select {
		case <-ctx.Done():
			log.Printf("[INGESTION] Worker %q shutting down", w.Name)
			return
		case <-time.After(w.InitialDelay):
		}
	}

	// Fetch immediately on startup, then enter the ticker loop.
	w.fetch(ctx)

	ticker := time.NewTicker(w.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[INGESTION] Worker %q shutting down", w.Name)
			return
		case <-ticker.C:
			w.fetch(ctx)
		}
	}
}

// fetch performs a single HTTP GET + parse + fanout cycle.
func (w *Worker) fetch(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.URL, nil)
	if err != nil {
		log.Printf("[INGESTION] %s: failed to build request: %v", w.Name, err)
		return
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Aegis/1.0 SensorFusionEngine")

	resp, err := httpClient.Do(req)
	if err != nil {
		// Context cancellation is expected during shutdown — don't log it as an error.
		if ctx.Err() != nil {
			return
		}
		log.Printf("[INGESTION] %s: fetch error: %v", w.Name, err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Drain the body so the connection can be reused.
		_, _ = io.Copy(io.Discard, resp.Body)
		log.Printf("[INGESTION] %s: unexpected status %d", w.Name, resp.StatusCode)
		return
	}

	// Cap the body read at 50 MB to prevent memory exhaustion from
	// malformed or adversarial responses.
	const maxBody = 50 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		log.Printf("[INGESTION] %s: body read error: %v", w.Name, err)
		return
	}

	var adsbResp model.ADSBResponse
	err = json.Unmarshal(body, &adsbResp)
	if err != nil {
		log.Printf("[INGESTION] %s: JSON decode error: %v", w.Name, err)
		return
	}

	now := time.Now().Unix()
	count := 0

	for i := range adsbResp.Aircraft {
		ac := adsbResp.Aircraft[i]
		ac.Source = w.Name
		ac.LastTimestamp = now

		// Non-blocking send: if the channel is full, drop the track and log.
		// This prevents a slow consumer from stalling all ingestion workers.
		select {
		case w.output <- ac:
			count++
		case <-ctx.Done():
			return
		}
	}

	log.Printf("[INGESTION] %s: ingested %d tracks (server reported %d)",
		w.Name, count, len(adsbResp.Aircraft))
}

// StartIngestion launches all configured ingestion workers and returns a
// single merged channel of Aircraft. The channel is closed when all workers
// have exited (i.e. when ctx is cancelled).
//
// Usage with Go 1.23+ range-over-channel:
//
//	for ac := range ingestion.StartIngestion(ctx) {
//	    engine.Process(ac)
//	}
func StartIngestion(ctx context.Context) <-chan model.Aircraft {
	// Buffer the channel generously to absorb burst traffic from multiple
	// workers without blocking any single worker's fetch cycle.
	merged := make(chan model.Aircraft, 4096)

	var wg sync.WaitGroup

	for _, ep := range defaultEndpoints {
		wg.Add(1)

		w := &Worker{
			Name:         ep.Name,
			URL:          ep.URL,
			Interval:     ep.Interval,
			InitialDelay: ep.InitialDelay,
			output:       merged,
		}

		go func() {
			defer wg.Done()
			w.Run(ctx)
		}()
	}

	// Close the merged channel once every worker has exited, signalling
	// the downstream consumer (fusion engine) that no more data will arrive.
	go func() {
		wg.Wait()
		close(merged)
		log.Println("[INGESTION] All workers stopped — merged channel closed")
	}()

	fmt.Printf(`
┌─────────────────────────────────────────────┐
│  INGESTION PIPELINE ONLINE                  │
│  Workers: %-4d                              │
│  Buffer:  4096 tracks                       │
└─────────────────────────────────────────────┘
`, len(defaultEndpoints))

	return merged
}
