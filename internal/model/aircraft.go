// Package model defines the core data types for the Aegis sensor fusion engine.
//
// All structs are optimized for Go 1.26's Green Tea GC by using value types
// exclusively (no *string, no pointer-to-struct fields). This minimizes pointer
// chasing and keeps GC scan overhead near zero. The Aircraft struct is designed
// to be stored by value inside maps and slices — never as a pointer.
package model

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// Altitude is a custom int32 that safely handles the "ground" string value
// returned by the ADSBexchange-compatible APIs.
type Altitude int32

// UnmarshalJSON parses an altitude field, converting "ground" or "null" to 0.
func (a *Altitude) UnmarshalJSON(b []byte) error {
	b = bytes.Trim(b, `"`)
	str := string(b)
	if len(str) == 0 || str == "ground" || str == "null" {
		*a = 0
		return nil
	}
	v, err := strconv.ParseInt(str, 10, 32)
	if err != nil {
		*a = 0
		return nil
	}
	*a = Altitude(v)
	return nil
}

// LastPosition holds the last known position when the regular lat/lon is stale.
type LastPosition struct {
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	SeenPos float64 `json:"seen_pos"`
	Nic     int32   `json:"nic"`
	Rc      int32   `json:"rc"`
}

// Aircraft represents a single ADS-B track. Every field is a value type to
// eliminate pointer chasing under Go 1.26's Green Tea garbage collector.
//
// JSON tags correspond to the ADSBexchange / airplanes.live / adsb.fi v2 API
// field names so we can unmarshal directly from the wire format.
//
// Layout note: fields are ordered largest → smallest alignment to avoid padding.
type Aircraft struct {
	// ── 8-byte aligned fields ────────────────────────────────────────────

	// Lat is the WGS-84 latitude in decimal degrees.
	Lat float64 `json:"lat"`

	// Lon is the WGS-84 longitude in decimal degrees.
	Lon float64 `json:"lon"`

	// Seen is the number of seconds since the last message of any kind.
	Seen float64 `json:"seen"`

	// SeenPos is the number of seconds since the last position update.
	SeenPos float64 `json:"seen_pos"`

	// LastTimestamp is the Unix epoch (seconds) of the most recent ingestion.
	// Used by the fusion engine for Freshest-Data-Wins arbitration.
	LastTimestamp int64 `json:"last_timestamp"`

	// RrLat is the rough estimated receiver latitude.
	RrLat float64 `json:"rr_lat"`

	// RrLon is the rough estimated receiver longitude.
	RrLon float64 `json:"rr_lon"`

	// GpsOkBefore is the timestamp before which GPS was working well.
	GpsOkBefore float64 `json:"gpsOkBefore"`

	// ── 4-byte aligned fields ────────────────────────────────────────────

	// AltBaro is the barometric altitude in feet.
	AltBaro Altitude `json:"alt_baro"`

	// AltGeom is the geometric (GPS) altitude in feet.
	AltGeom Altitude `json:"alt_geom"`

	// BaroRate is the barometric vertical rate in feet per minute.
	BaroRate int32 `json:"baro_rate"`

	// GeomRate is the geometric vertical rate in feet per minute.
	GeomRate int32 `json:"geom_rate"`

	// NavAltitude is the selected navigation altitude (MCP/FCU) in feet.
	NavAltitude int32 `json:"nav_altitude_mcp"`

	// DbFlags encodes bitwise database flags (military, interesting, etc.).
	DbFlags int32 `json:"dbFlags"`

	// Gs is the ground speed in knots.
	Gs float32 `json:"gs"`

	// Track is the true track angle over ground in degrees [0, 360).
	Track float32 `json:"track"`

	// Rssi is the recent signal strength in dBFS.
	Rssi float32 `json:"rssi"`

	// NavHeading is the selected navigation heading in degrees.
	NavHeading float32 `json:"nav_heading"`

	// NavQnh is the altimeter setting (QFE or QNH/QNE) in hPa.
	NavQnh float32 `json:"nav_qnh"`

	// Nic is the Navigation Integrity Category.
	Nic int32 `json:"nic"`

	// Rc is the Radius of Containment in meters.
	Rc int32 `json:"rc"`

	// Version is the ADS-B Version Number.
	Version int32 `json:"version"`

	// NicBaro is the Navigation Integrity Category for Barometric Altitude.
	NicBaro int32 `json:"nic_baro"`

	// NacP is the Navigation Accuracy for Position.
	NacP int32 `json:"nac_p"`

	// NacV is the Navigation Accuracy for Velocity.
	NacV int32 `json:"nac_v"`

	// Sil is the Source Integrity Level.
	Sil int32 `json:"sil"`

	// Gva is the Geometric Vertical Accuracy.
	Gva int32 `json:"gva"`

	// Sda is the System Design Assurance.
	Sda int32 `json:"sda"`

	// Alert is the Flight status alert bit.
	Alert int32 `json:"alert"`

	// Spi is the Flight status special position identification bit.
	Spi int32 `json:"spi"`

	// Ias is the indicated air speed in knots.
	Ias int32 `json:"ias"`

	// Tas is the true air speed in knots.
	Tas int32 `json:"tas"`

	// Oat is the outer/static air temperature in Celsius.
	Oat int32 `json:"oat"`

	// Tat is the total air temperature in Celsius.
	Tat int32 `json:"tat"`

	// NavAltitudeFms is the selected altitude from the FMS in feet.
	NavAltitudeFms int32 `json:"nav_altitude_fms"`

	// Mach is the Mach number.
	Mach float32 `json:"mach"`

	// TrackRate is the rate of change of track in degrees/second.
	TrackRate float32 `json:"track_rate"`

	// Roll is the roll angle in degrees.
	Roll float32 `json:"roll"`

	// MagHeading is the heading clockwise from magnetic north.
	MagHeading float32 `json:"mag_heading"`

	// TrueHeading is the heading clockwise from true north.
	TrueHeading float32 `json:"true_heading"`

	// Wd is the calculated wind direction.
	Wd float32 `json:"wd"`

	// Ws is the calculated wind speed.
	Ws float32 `json:"ws"`

	// ── struct/interface fields ──────────────────────────────────────────

	// LastPosition holds the fallback position data.
	LastPosition LastPosition `json:"lastPosition"`

	// AcasRa holds experimental ACAS RA data (subject to change, so we keep it as raw bytes).
	AcasRa json.RawMessage `json:"acas_ra"`

	// ── string fields (value types, not *string) ─────────────────────────

	// Hex is the ICAO 24-bit address in lowercase hex. Primary key.
	Hex string `json:"hex"`

	// Flight is the callsign / flight number, space-trimmed.
	Flight string `json:"flight"`

	// Squawk is the 4-digit octal transponder code (e.g. "7700").
	Squawk string `json:"squawk"`

	// Category is the emitter category (e.g. "A1" .. "A7", "B1", etc.).
	Category string `json:"category"`

	// Type is the aircraft type designator (e.g. "B738").
	Type string `json:"t"`

	// Desc is the aircraft description (e.g. "CASA C-295 Persuader").
	Desc string `json:"desc"`

	// Registration is the tail number / registration (e.g. "N12345").
	Registration string `json:"r"`

	// Emergency is the ADS-B emergency/priority status string.
	Emergency string `json:"emergency"`

	// Source identifies which API source provided this track.
	Source string `json:"source"`

	// ThreatLevel is the computed threat classification.
	// One of: NORMAL, CAUTION, WARNING, EMERGENCY.
	ThreatLevel string `json:"threat_level"`

	// MitigationRecommendation is the human-readable action recommendation
	// produced by the anomaly detector.
	MitigationRecommendation string `json:"mitigation"`

	// MsgType is the type of underlying messages (e.g. "adsb_icao").
	MsgType string `json:"type"`

	// SilType is the interpretation of SIL (e.g. "perhour", "persample").
	SilType string `json:"sil_type"`

	// ── slice fields ─────────────────────────────────────────────────────
	// Note: Slices contain pointers internally, but are necessary for these array fields.

	// Mlat is a list of fields derived from MLAT data.
	Mlat []string `json:"mlat"`

	// Tisb is a list of fields derived from TIS-B data.
	Tisb []string `json:"tisb"`

	// NavModes is a set of engaged automation modes (e.g. 'autopilot', 'vnav').
	NavModes []string `json:"nav_modes"`
}

// AirPicture is the global air picture: a map from ICAO hex to Aircraft value.
// Values are stored by value (not pointer) to keep GC pressure minimal.
type AirPicture = map[string]Aircraft

// PlotData is a minimal subset of Aircraft used strictly for egress to the frontend.
// By stripping out unused ADSB data, we significantly reduce the 10Hz WebSocket
// broadcast payload size, saving bandwidth and client-side memory.
type PlotData struct {
	Hex          string   `json:"hex"`
	Flight       string   `json:"flight"`
	Lat          float64  `json:"lat"`
	Lon          float64  `json:"lon"`
	AltBaro      Altitude `json:"alt_baro"`
	Gs           float32  `json:"gs"`
	Track        float32  `json:"track"`
	Squawk       string   `json:"squawk"`
	Registration string   `json:"r"`
	Type         string   `json:"t"`
	ThreatLevel  string   `json:"threat_level"`
	Mitigation   string   `json:"mitigation"`
}

// ADSBResponse is the top-level JSON envelope returned by ADSBexchange-compatible
// APIs (airplanes.live, adsb.fi, etc.).
type ADSBResponse struct {
	// Now is the server-side Unix timestamp (fractional seconds).
	Now float64 `json:"now"`

	// Ctime is the time this file was cached.
	Ctime float64 `json:"ctime"`

	// Total is the total aircraft returned.
	Total int `json:"total"`

	// Ptime is the server processing time in milliseconds.
	Ptime int `json:"ptime"`

	// Msg shows if there is an error.
	Msg string `json:"msg"`

	// Aircraft is the list of aircraft tracks in this response.
	// Stored as a slice of values — no pointer indirection.
	Aircraft []Aircraft `json:"ac"`
}
