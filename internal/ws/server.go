// Package ws implements the Aegis WebSocket egress server.
//
// The server accepts WebSocket connections on a configurable HTTP endpoint,
// maintains a set of active clients, and broadcasts a JSON snapshot of the
// fused air picture at a configurable tick rate (default: 10 Hz / 100 ms).
//
// Client lifecycle:
//  1. A new connection is accepted and added to the clients map.
//  2. A read goroutine drains incoming frames (keepalive / close detection).
//  3. The broadcast loop writes the latest snapshot to every connected client.
//  4. On write error or close frame, the client is removed from the map.
package ws

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/project-aegis/aegis/internal/fusion"
	"github.com/project-aegis/aegis/internal/model"
)

// BroadcastPayload is the JSON structure sent to each WebSocket client on
// every tick. All fields are value types for Green Tea GC friendliness.
type BroadcastPayload struct {
	Aircraft  []model.PlotData   `json:"aircraft"`
	Stats     fusion.FusionStats `json:"stats"`
	Timestamp int64              `json:"timestamp"`
}

// Server is the WebSocket egress server.
type Server struct {
	// engine is the fusion engine we read snapshots from.
	engine *fusion.Engine

	// mu protects the clients map.
	mu sync.Mutex

	// clients tracks all active WebSocket connections.
	clients map[*websocket.Conn]bool

	// tickRate is the broadcast interval (default 100ms = 10 Hz).
	tickRate time.Duration
}

// New creates a new WebSocket Server wired to the given fusion Engine.
func New(engine *fusion.Engine) *Server {
	return &Server{
		engine:   engine,
		clients:  make(map[*websocket.Conn]bool),
		tickRate: 1 * time.Second,
	}
}

// HandleWS is the net/http handler for WebSocket upgrade requests.
// It accepts the upgrade, registers the connection, and starts a read loop
// for keepalive and close detection.
//
// Mount this on your ServeMux:
//
//	mux.HandleFunc("GET /ws", wsServer.HandleWS)
func (s *Server) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Allow all origins during development. In production, restrict this
		// to the frontend's origin.
		InsecureSkipVerify: true,
	})
	if err != nil {
		log.Printf("[WS] Accept error: %v", err)
		return
	}

	// Register the client.
	s.mu.Lock()
	s.clients[conn] = true
	clientCount := len(s.clients)
	s.mu.Unlock()

	log.Printf("[WS] Client connected (%d total)", clientCount)

	// The read loop runs until the client disconnects or sends a close frame.
	// We MUST block the HTTP handler here. If the handler returns, r.Context()
	// is immediately cancelled, killing the WebSocket connection.
	s.readLoop(r.Context(), conn)
}

// readLoop drains incoming WebSocket frames from a client. When the client
// disconnects (or sends a close frame), we remove it from the clients map.
func (s *Server) readLoop(ctx context.Context, conn *websocket.Conn) {
	defer s.removeClient(conn)

	for {
		// Read blocks until a message arrives or the connection closes.
		_, _, err := conn.Read(ctx)
		if err != nil {
			// Any error here (close, network, context) means the client
			// is gone. The deferred removeClient handles cleanup.
			return
		}
		// Discard the message — we don't process inbound data.
	}
}

// removeClient unregisters a WebSocket connection and closes it.
func (s *Server) removeClient(conn *websocket.Conn) {
	s.mu.Lock()
	delete(s.clients, conn)
	remaining := len(s.clients)
	s.mu.Unlock()

	// Close with a normal closure status. Ignore errors — the connection
	// may already be dead.
	_ = conn.Close(websocket.StatusNormalClosure, "server closing connection")

	log.Printf("[WS] Client disconnected (%d remaining)", remaining)
}

// Broadcast starts the 10 Hz broadcast loop. It takes a snapshot from the
// fusion engine on every tick, serializes it to JSON, and writes it to every
// connected client. Clients that fail a write are removed.
//
// This method blocks until ctx is cancelled.
func (s *Server) Broadcast(ctx context.Context) {
	ticker := time.NewTicker(s.tickRate)
	defer ticker.Stop()

	log.Printf("[WS] Broadcast loop started (tick rate: %s)", s.tickRate)

	for {
		select {
		case <-ctx.Done():
			log.Println("[WS] Broadcast loop stopping")
			s.closeAllClients()
			return
		case <-ticker.C:
			s.broadcastTick(ctx)
		}
	}
}

// broadcastTick performs a single broadcast cycle.
func (s *Server) broadcastTick(ctx context.Context) {
	// Take a snapshot (under RLock inside the engine).
	aircraft, stats := s.engine.Snapshot()

	// Skip broadcast if no clients are connected (avoid unnecessary JSON marshaling).
	s.mu.Lock()
	if len(s.clients) == 0 {
		s.mu.Unlock()
		return
	}
	// Copy the client set so we can release the lock before writing.
	clients := make([]*websocket.Conn, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.Unlock()

	// Map the full aircraft structs to the lightweight PlotData subset
	plotData := make([]model.PlotData, 0, len(aircraft))
	for _, ac := range aircraft {
		plotData = append(plotData, model.PlotData{
			Hex:          ac.Hex,
			Flight:       ac.Flight,
			Lat:          ac.Lat,
			Lon:          ac.Lon,
			AltBaro:      ac.AltBaro,
			Gs:           ac.Gs,
			Track:        ac.Track,
			Squawk:       ac.Squawk,
			Registration: ac.Registration,
			Type:         ac.Type,
			ThreatLevel:  ac.ThreatLevel,
			Mitigation:   ac.MitigationRecommendation,
		})
	}

	payload := BroadcastPayload{
		Aircraft:  plotData,
		Stats:     stats,
		Timestamp: time.Now().Unix(),
	}

	data, err := json.Marshal(payload)
	if err != nil {
		log.Printf("[WS] JSON marshal error: %v", err)
		return
	}

	// Write to each client. Failed writes trigger removal.
	for _, conn := range clients {
		// Use a write deadline to prevent slow clients from blocking the
		// broadcast loop. Each client gets 5 seconds to accept the frame.
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)

		err := conn.Write(writeCtx, websocket.MessageText, data)
		cancel()

		if err != nil {
			// Write failed — remove this client in the background to avoid
			// blocking the broadcast loop.
			go s.removeClient(conn)
		}
	}
}

// closeAllClients gracefully closes every connected WebSocket client.
// Called during server shutdown.
func (s *Server) closeAllClients() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for conn := range s.clients {
		_ = conn.Close(websocket.StatusGoingAway, "server shutting down")
		delete(s.clients, conn)
	}

	log.Println("[WS] All clients disconnected")
}
