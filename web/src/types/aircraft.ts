export interface Aircraft {
  hex: string;
  flight: string;
  lat: number;
  lon: number;
  alt_baro: number;
  gs: number;
  track: number;
  squawk: string;
  r: string;
  t: string;
  threat_level: ThreatLevel;
  mitigation: string;
}

export type ThreatLevel = 'NORMAL' | 'CAUTION' | 'WARNING' | 'EMERGENCY';

export interface FusionStats {
  tracks_total: number;
  tracks_updated: number;
  tracks_new: number;
  tracks_dropped: number;
  emergency_count: number;
  last_update_time: number;
  server_start_time: number;
  source_count: number;
  rolling_drop_rate: number;
}

export interface WSMessage {
  aircraft: Aircraft[];
  stats: FusionStats;
  timestamp: number;
}

export const THREAT_COLORS: Record<ThreatLevel, string> = {
  NORMAL: '#06b6d4',
  CAUTION: '#eab308',
  WARNING: '#f97316',
  EMERGENCY: '#ef4444',
};

export const THREAT_GLOW: Record<ThreatLevel, string> = {
  NORMAL: 'rgba(6, 182, 212, 0.3)',
  CAUTION: 'rgba(234, 179, 8, 0.5)',
  WARNING: 'rgba(249, 115, 22, 0.6)',
  EMERGENCY: 'rgba(239, 68, 68, 0.8)',
};

export const THREAT_PRIORITY: Record<ThreatLevel, number> = {
  EMERGENCY: 0,
  WARNING: 1,
  CAUTION: 2,
  NORMAL: 3,
};
