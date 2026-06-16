import { create } from 'zustand';
import type { Aircraft, FusionStats, WSMessage } from '@/types/aircraft';

interface AegisState {
  airPicture: Map<string, Aircraft>;
  stats: FusionStats | null;
  connected: boolean;
  lastUpdate: number;
  emergencyTracks: Aircraft[];

  connect: () => void;
  disconnect: () => void;
  updateFromMessage: (msg: WSMessage) => void;
}

let ws: WebSocket | null = null;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
let reconnectAttempt = 0;
const MAX_RECONNECT_DELAY = 30000;

function getReconnectDelay(): number {
  const delay = Math.min(1000 * Math.pow(2, reconnectAttempt), MAX_RECONNECT_DELAY);
  reconnectAttempt++;
  return delay;
}

export const useAegisStore = create<AegisState>((set, get) => ({
  airPicture: new Map(),
  stats: null,
  connected: false,
  lastUpdate: 0,
  emergencyTracks: [],

  connect: () => {
    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
      return;
    }

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const wsUrl = `${protocol}//${window.location.host}/ws`;

    try {
      ws = new WebSocket(wsUrl);
    } catch {
      // Fallback for development
      ws = new WebSocket('ws://localhost:8080/ws');
    }

    ws.onopen = () => {
      reconnectAttempt = 0;
      set({ connected: true });
      console.log('[AEGIS] WebSocket connected');
    };

    ws.onmessage = (event) => {
      try {
        const msg: WSMessage = JSON.parse(event.data);
        get().updateFromMessage(msg);
      } catch (err) {
        console.error('[AEGIS] Failed to parse WS message:', err);
      }
    };

    ws.onclose = () => {
      set({ connected: false });
      ws = null;
      console.log('[AEGIS] WebSocket disconnected');

      // Reconnect with exponential backoff
      const delay = getReconnectDelay();
      console.log(`[AEGIS] Reconnecting in ${delay}ms...`);
      reconnectTimer = setTimeout(() => {
        get().connect();
      }, delay);
    };

    ws.onerror = (err) => {
      console.error('[AEGIS] WebSocket error:', err);
    };
  },

  disconnect: () => {
    if (reconnectTimer) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
    reconnectAttempt = 0;
    if (ws) {
      ws.onclose = null; // Prevent reconnection
      ws.close();
      ws = null;
    }
    set({ connected: false });
  },

  updateFromMessage: (msg: WSMessage) => {
    const newPicture = new Map<string, Aircraft>();

    for (const ac of msg.aircraft) {
      newPicture.set(ac.hex, ac);
    }

    // Compute emergency tracks
    const emergencyTracks = Array.from(newPicture.values())
      .filter((ac) => ac.threat_level !== 'NORMAL')
      .sort((a, b) => {
        const priority: Record<string, number> = {
          EMERGENCY: 0,
          WARNING: 1,
          CAUTION: 2,
          NORMAL: 3,
        };
        const diff = (priority[a.threat_level] ?? 3) - (priority[b.threat_level] ?? 3);
        if (diff !== 0) return diff;
        return a.hex.localeCompare(b.hex);
      });

    set({
      airPicture: newPicture,
      stats: msg.stats,
      lastUpdate: msg.timestamp,
      emergencyTracks,
    });
  },
}));
