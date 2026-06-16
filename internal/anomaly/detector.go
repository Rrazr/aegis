// Package anomaly implements the Aegis threat classification and anomaly
// detection engine.
//
// The detector evaluates each aircraft track against a priority-ordered rule
// set. Rules never downgrade a threat level — if a track is already classified
// as EMERGENCY, a later rule that would assign CAUTION is silently skipped.
// This ensures that the most severe applicable classification always wins.
package anomaly

import (
	"log"
	"strings"

	"github.com/project-aegis/aegis/internal/model"
)

// ── Threat level constants (ordered by severity) ─────────────────────────────

const (
	LevelNormal    = "NORMAL"
	LevelCaution   = "CAUTION"
	LevelWarning   = "WARNING"
	LevelEmergency = "EMERGENCY"
)

// severityRank maps each threat level to a numeric rank for comparison.
// Higher rank = more severe. This lets us implement the non-downgrade policy.
var severityRank = map[string]int{
	LevelNormal:    0,
	LevelCaution:   1,
	LevelWarning:   2,
	LevelEmergency: 3,
}

// Detector is the stateless anomaly evaluation engine. It is safe for
// concurrent use because it carries no mutable state — all evaluation is
// purely functional (reads input, writes output fields on the Aircraft).
type Detector struct{}

// New creates a new Detector. The detector is stateless so this is trivial,
// but we use a constructor for consistency with the rest of the codebase.
func New() *Detector {
	return &Detector{}
}

// Evaluate inspects an Aircraft and mutates its ThreatLevel and
// MitigationRecommendation fields in place. Rules are evaluated in priority
// order (highest severity first), and a lower-severity rule will never
// overwrite a higher-severity classification.
//
// Rule set (in evaluation order):
//  1. Squawk 7500 → EMERGENCY (hijack)
//  2. Squawk 7700 → EMERGENCY (general emergency)
//  3. Squawk 7600 → WARNING  (radio failure)
//  4. BaroRate |val| > 4000 → CAUTION (abnormal vertical rate)
//  5. AltBaro < 1000 AND Gs > 300 → WARNING (low-alt high-speed)
//  6. Default → NORMAL
func (d *Detector) Evaluate(ac *model.Aircraft) {
	// Start with the lowest classification. Each rule may only upgrade.
	ac.ThreatLevel = LevelNormal
	ac.MitigationRecommendation = ""

	squawk := strings.TrimSpace(ac.Squawk)

	// ── Rule 1: Squawk 7500 — Hijack ────────────────────────────────────
	if squawk == "7500" {
		upgrade(ac, LevelEmergency,
			"HIJACK ALERT — Notify authorities. Track closely.")
	}

	// ── Rule 2: Squawk 7700 — General Emergency ─────────────────────────
	if squawk == "7700" {
		upgrade(ac, LevelEmergency,
			"GENERAL EMERGENCY — Prepare emergency services. Clear airspace.")
	}

	// ── Rule 3: Squawk 7600 — Radio Failure ─────────────────────────────
	if squawk == "7600" {
		upgrade(ac, LevelWarning,
			"RADIO FAILURE — Aircraft may not respond to ATC. Monitor trajectory.")
	}

	// ── Rule 4: Abnormal vertical rate (|baro_rate| > 4000 ft/min) ──────
	if ac.BaroRate < -4000 || ac.BaroRate > 4000 {
		upgrade(ac, LevelCaution,
			"ABNORMAL VERTICAL RATE — Monitor for potential loss of control.")
	}

	// ── Rule 5: Low altitude + high speed ───────────────────────────────
	if ac.AltBaro < 1000 && ac.AltBaro > 0 && ac.Gs > 300 {
		upgrade(ac, LevelWarning,
			"LOW ALTITUDE HIGH SPEED — Possible military or unauthorized operation.")
	}

	// Log notable detections for operational awareness.
	if ac.ThreatLevel != LevelNormal {
		log.Printf("[ANOMALY] %s (%s) → %s | squawk=%s alt=%d gs=%.0f baro_rate=%d",
			ac.Hex, strings.TrimSpace(ac.Flight), ac.ThreatLevel,
			squawk, ac.AltBaro, ac.Gs, ac.BaroRate)
	}
}

// upgrade conditionally promotes an aircraft's threat level. It only applies
// the new level if it is strictly more severe than the current one, enforcing
// the non-downgrade policy.
func upgrade(ac *model.Aircraft, level, mitigation string) {
	current := severityRank[ac.ThreatLevel]
	proposed := severityRank[level]

	if proposed > current {
		ac.ThreatLevel = level
		ac.MitigationRecommendation = mitigation
	}
}
