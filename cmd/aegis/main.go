// Command aegis is the entry point for the Aegis C2 Sensor Fusion Engine.
//
// It wires together the ingestion pipeline, fusion engine, anomaly detector,
// and WebSocket egress server into a single HTTP service on port 8080.
//
// Graceful shutdown is handled via OS signal interception (SIGINT / SIGTERM).
// All goroutines are coordinated through a single context.Context rooted at
// signal.NotifyContext.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/project-aegis/aegis/internal/anomaly"
	"github.com/project-aegis/aegis/internal/fusion"
	"github.com/project-aegis/aegis/internal/ingestion"
	"github.com/project-aegis/aegis/internal/ws"
)

// ── ASCII banner ─────────────────────────────────────────────────────────────

const banner = `
╔══════════════════════════════════════════════════════════════╗
║                                                              ║
║     █████╗ ███████╗ ██████╗ ██╗███████╗                      ║
║    ██╔══██╗██╔════╝██╔════╝ ██║██╔════╝                      ║
║    ███████║█████╗  ██║  ███╗██║███████╗                      ║
║    ██╔══██║██╔══╝  ██║   ██║██║╚════██║                      ║
║    ██║  ██║███████╗╚██████╔╝██║███████║                      ║
║    ╚═╝  ╚═╝╚══════╝ ╚═════╝ ╚═╝╚══════╝                      ║
║                                                              ║
║    C2 Sensor Fusion Engine v1.0                              ║
║    Real-Time ADS-B Track Correlation & Anomaly Detection     ║
║                                                              ║
╠══════════════════════════════════════════════════════════════╣
║  HTTP Server   :  localhost:8080                             ║
║  WebSocket     :  ws://localhost:8080/ws                     ║
║  Health Check  :  http://localhost:8080/api/health           ║
║  Stats         :  http://localhost:8080/api/stats            ║
║  Sample Track  :  http://localhost:8080/api/sample           ║
╚══════════════════════════════════════════════════════════════╝
`

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds | log.Lshortfile)
	fmt.Print(banner)

	// ── Root context with graceful shutdown ───────────────────────────
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ── 1. Create the anomaly detector ───────────────────────────────
	detector := anomaly.New()
	log.Println("[MAIN] Anomaly detector initialized")

	// ── 2. Create the fusion engine ──────────────────────────────────
	engine := fusion.New(detector)
	log.Println("[MAIN] Fusion engine initialized")

	// ── 3. Start the ingestion pipeline ──────────────────────────────
	incoming := ingestion.StartIngestion(ctx)
	log.Println("[MAIN] Ingestion pipeline started")

	// ── 4. Start the fusion engine goroutine ─────────────────────────
	go engine.Run(ctx, incoming)
	log.Println("[MAIN] Fusion engine goroutine launched")

	// ── 5. Create the WebSocket egress server ────────────────────────
	wsServer := ws.New(engine)
	go wsServer.Broadcast(ctx)
	log.Println("[MAIN] WebSocket broadcast goroutine launched")

	// ── 6. Build the HTTP ServeMux ───────────────────────────────────
	mux := http.NewServeMux()

	// WebSocket upgrade endpoint.
	mux.HandleFunc("GET /ws", wsServer.HandleWS)

	// Health check — returns 200 OK with basic server info.
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)

		health := map[string]any{
			"status":  "operational",
			"service": "aegis-fusion-engine",
			"version": "1.0.0",
			"uptime":  time.Since(startTime).String(),
		}

		_ = json.NewEncoder(w).Encode(health)
	})

	// Fusion stats endpoint — returns the current engine metrics.
	mux.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		_, stats := engine.Snapshot()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stats)
	})

	// Sample endpoint — returns a single raw aircraft for debugging in the terminal.
	mux.HandleFunc("GET /api/sample", func(w http.ResponseWriter, r *http.Request) {
		aircraft, _ := engine.Snapshot()
		w.Header().Set("Content-Type", "application/json")
		
		if len(aircraft) == 0 {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "No aircraft data currently ingested"})
			return
		}
		
		// Return the first aircraft, beautifully formatted.
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(aircraft[0])
	})

	// Static file server for the production frontend build.
	// Falls back gracefully if the directory doesn't exist.
	webDir := "./web/dist"
	if info, err := os.Stat(webDir); err == nil && info.IsDir() {
		log.Printf("[MAIN] Serving static files from %s", webDir)
		mux.Handle("GET /", http.FileServer(http.Dir(webDir)))
	} else {
		// No frontend build — serve a simple JSON landing page.
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			// Only handle the exact root path; let other paths 404.
			if r.URL.Path != "/" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"service": "Aegis C2 Sensor Fusion Engine",
				"version": "1.0.0",
				"ws":      "ws://localhost:8080/ws",
				"health":  "/api/health",
				"stats":   "/api/stats",
			})
		})
	}

	// ── 7. Wrap with CORS middleware ─────────────────────────────────
	handler := corsMiddleware(mux)

	// ── 8. Start the HTTP server ─────────────────────────────────────
	srv := &http.Server{
		Addr:              "localhost:8080",
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Run the HTTP server in a goroutine so we can listen for shutdown.
	go func() {
		log.Println("[MAIN] HTTP server listening on localhost:8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[MAIN] HTTP server error: %v", err)
		}
	}()

	// ── 9. Wait for shutdown signal ──────────────────────────────────
	<-ctx.Done()
	log.Println("[MAIN] Shutdown signal received — draining connections...")

	// Give active connections 10 seconds to finish.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[MAIN] HTTP server shutdown error: %v", err)
	}

	log.Println("[MAIN] Aegis engine stopped. All systems offline.")
}

// startTime records when the process started, used for uptime reporting.
var startTime = time.Now()

// corsMiddleware wraps an http.Handler to add permissive CORS headers.
// This allows any origin during development. For production, restrict
// Access-Control-Allow-Origin to the frontend's origin.
func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Max-Age", "86400")

		// Handle preflight requests.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
