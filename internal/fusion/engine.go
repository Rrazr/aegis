// Package fusion implements the Aegis track correlation and fusion engine.
//
// The engine maintains a global "air picture" — a map from ICAO hex code to
// the most current Aircraft data. It ingests tracks from the ingestion pipeline,
// runs each through the anomaly detector, and applies Freshest-Data-Wins
// arbitration: a new observation only overwrites an existing track if its
// timestamp is newer.
//
// Concurrency model:
//   - The tracks map is protected by a sync.RWMutex.
//   - The Run loop is the sole writer (holds Lock).
//   - Snapshot and Tracks are readers (hold RLock).
//   - Stats are updated atomically-safe under the same mutex.
//
// A background cleanup goroutine periodically evicts tracks that have not been
// updated within a configurable staleness window (default: 60 seconds).
package fusion

import (
	"context"
	// "iter"
	"log"
	"sync"
	"time"

	"github.com/project-aegis/aegis/internal/anomaly"
	"github.com/project-aegis/aegis/internal/model"
)

// ── Configuration constants ──────────────────────────────────────────────────

const (
	// staleThreshold is the maximum age (in seconds) before a track is
	// considered stale and evicted from the air picture.
	staleThreshold = 60

	// cleanupInterval controls how often the stale-track reaper runs.
	cleanupInterval = 10 * time.Second
)

// FusionStats holds operational metrics for the fusion engine.
// All fields are value types — no pointers, safe to copy.
type FusionStats struct {
	TracksTotal     int     `json:"tracks_total"`
	TracksUpdated   int64   `json:"tracks_updated"`
	TracksNew       int64   `json:"tracks_new"`
	TracksDropped   int64   `json:"tracks_dropped"`
	EmergencyCount  int     `json:"emergency_count"`
	LastUpdateTime  int64   `json:"last_update_time"`
	ServerStartTime int64   `json:"server_start_time"`
	SourceCount     int     `json:"source_count"`
	RollingDropRate float64 `json:"rolling_drop_rate"`
}

// Engine is the core track correlation engine. It holds the global air picture
// and fuses incoming tracks from all ingestion sources.
type Engine struct {
	// mu protects tracks and stats. Writers take Lock(); readers take RLock().
	mu sync.RWMutex

	// tracks is the live air picture, keyed by ICAO hex.
	tracks model.AirPicture

	// anomalyDetector evaluates each incoming track for threat classification.
	anomalyDetector *anomaly.Detector

	// stats holds running operational counters.
	stats FusionStats

	// sourceLastSeen tracks the last time a message was received from each source.
	sourceLastSeen map[string]int64

	// lastStats is a snapshot of the stats from the previous cleanup interval.
	lastStats FusionStats
}

// New creates a new fusion Engine wired to the given anomaly Detector.
func New(detector *anomaly.Detector) *Engine {
	return &Engine{
		tracks:          make(model.AirPicture, 8192),
		anomalyDetector: detector,
		stats: FusionStats{
			ServerStartTime: time.Now().Unix(),
		},
		sourceLastSeen: make(map[string]int64),
	}
}

// Run is the engine's main loop. It reads Aircraft values from the incoming
// channel (blocking via range-over-channel, Go 1.23+), evaluates each for
// anomalies, and upserts into the air picture using Freshest-Data-Wins.
//
// Run also launches the periodic stale-track cleanup goroutine.
//
// This method blocks until the incoming channel is closed or ctx is cancelled.
func (e *Engine) Run(ctx context.Context, incoming <-chan model.Aircraft) {
	log.Println("[FUSION] Engine started — consuming from ingestion pipeline")

	// Launch the stale-track reaper in the background.
	go e.cleanupLoop(ctx)

	// Range-over-channel (Go 1.23+): the loop terminates when `incoming`
	// is closed, which happens when all ingestion workers have stopped.
	for ac := range incoming {
		// Check for context cancellation between tracks.
		select {
		case <-ctx.Done():
			log.Println("[FUSION] Engine shutting down (context cancelled)")
			return
		default:
		}

		e.process(ac)
	}

	log.Println("[FUSION] Incoming channel closed — engine stopping")
}

// process handles a single incoming aircraft track.
func (e *Engine) process(ac model.Aircraft) {
	// ── Step 1: Anomaly evaluation (stateless, no lock needed) ───────
	e.anomalyDetector.Evaluate(&ac)

	// ── Step 2: Upsert into the air picture under write lock ─────────
	e.mu.Lock()

	if ac.Source != "" {
		e.sourceLastSeen[ac.Source] = time.Now().Unix()
	}

	existing, exists := e.tracks[ac.Hex]

	if exists {
		// Freshest-Data-Wins: only update if the incoming data is newer.
		if ac.LastTimestamp >= existing.LastTimestamp {
			// Description priority rule: adsb.fi > airplanes.live.
			// If this update is from airplanes.live, NEVER overwrite an existing description.
			if ac.Source == "apl-mil" && existing.Desc != "" {
				ac.Desc = existing.Desc
			} else if ac.Desc == "" && existing.Desc != "" {
				// General fallback: never lose an existing description if the new one is empty.
				ac.Desc = existing.Desc
			}

			// Preserve existing state if the new update is a partial/positionless packet.
			// (ADS-B often sends altitude, position, and callsign in separate packets)
			if ac.Lat == 0 && ac.Lon == 0 {
				ac.Lat = existing.Lat
				ac.Lon = existing.Lon
			}

			e.tracks[ac.Hex] = ac
			e.stats.TracksUpdated++
		} else {
			// Drop old data
			e.stats.TracksDropped++
		}
	} else {
		// Brand new track.
		e.tracks[ac.Hex] = ac
		e.stats.TracksNew++
	}

	// Recount emergency tracks every update (cheap, O(1) amortized over
	// the map scan we skip — we simply check the current track).
	e.stats.TracksTotal = len(e.tracks)
	e.stats.LastUpdateTime = time.Now().Unix()

	e.mu.Unlock()
}

// Snapshot returns a point-in-time copy of all tracks and the current stats.
// The returned slice is a deep copy — callers can read/serialize it without
// holding any locks.
func (e *Engine) Snapshot() ([]model.Aircraft, FusionStats) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	snapshot := make([]model.Aircraft, 0, len(e.tracks))
	emergencyCount := 0

	for _, ac := range e.tracks {
		snapshot = append(snapshot, ac)
		if ac.ThreatLevel == anomaly.LevelEmergency || ac.ThreatLevel == anomaly.LevelWarning {
			emergencyCount++
		}
	}

	stats := e.stats
	stats.EmergencyCount = emergencyCount

	now := time.Now().Unix()
	activeSources := 0
	for _, lastSeen := range e.sourceLastSeen {
		if now-lastSeen <= 10 { // Active within the last 10 seconds
			activeSources++
		}
	}
	stats.SourceCount = activeSources

	return snapshot, stats
}

// Tracks returns a Go 1.23+ iterator (iter.Seq[model.Aircraft]) that yields
// each track in the air picture. The RLock is held for the duration of the
// iteration — callers should consume the iterator promptly.
//
// Usage:
//
//	for ac := range engine.Tracks() {
//	    fmt.Println(ac.Hex, ac.Flight)
//	}
// func (e *Engine) Tracks() iter.Seq[model.Aircraft] {
// 	return func(yield func(model.Aircraft) bool) {
// 		e.mu.RLock()
// 		defer e.mu.RUnlock()

// 		for _, ac := range e.tracks {
// 			if !yield(ac) {
// 				return
// 			}
// 		}
// 	}
// }

// cleanupLoop periodically removes stale tracks from the air picture.
// A track is stale if it has not been updated within staleThreshold seconds.
func (e *Engine) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.evictStaleTracks()
		}
	}
}

// evictStaleTracks scans the air picture and removes tracks whose
// LastTimestamp is older than staleThreshold seconds ago.
func (e *Engine) evictStaleTracks() {
	cutoff := time.Now().Unix() - staleThreshold

	e.mu.Lock()
	defer e.mu.Unlock()

	before := len(e.tracks)

	for hex, ac := range e.tracks {
		if ac.LastTimestamp < cutoff {
			delete(e.tracks, hex)
		}
	}

	after := len(e.tracks)
	e.stats.TracksTotal = after

	if evicted := before - after; evicted > 0 {
		log.Printf("[FUSION] Evicted %d stale tracks (%d → %d)", evicted, before, after)
	}

	// Calculate rolling drop rate over the last interval
	droppedDelta := float64(e.stats.TracksDropped - e.lastStats.TracksDropped)
	updatedDelta := float64(e.stats.TracksUpdated - e.lastStats.TracksUpdated)
	newDelta := float64(e.stats.TracksNew - e.lastStats.TracksNew)
	totalDelta := droppedDelta + updatedDelta + newDelta

	if totalDelta > 0 {
		e.stats.RollingDropRate = droppedDelta / totalDelta
	} else {
		e.stats.RollingDropRate = 0
	}

	e.lastStats = e.stats
}
