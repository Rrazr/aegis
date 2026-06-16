# Aegis — C2 Distributed Sensor Fusion Engine

A real-time Command and Control (C2) system that performs distributed sensor fusion from multiple ADS-B flight telemetry sources, rendering a unified global air picture on a WebGL-powered 3D globe.

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        AEGIS C2 ENGINE                          │
├─────────────────────────────────────────────────────────────────┤
│                                                                 │
│  ┌──────────────┐  ┌──────────────┐                            │
│  │ airplanes.live│  │  adsb.fi     │   Ingestion Workers       │
│  │   Worker      │  │   Worker     │   (Concurrent Fetchers)   │
│  └──────┬───────┘  └──────┬───────┘                            │
│         │                  │                                    │
│         └────────┬─────────┘                                    │
│                  ▼                                              │
│         ┌────────────────┐                                      │
│         │  Go Channel    │   Unified Aircraft Stream            │
│         └────────┬───────┘                                      │
│                  ▼                                              │
│         ┌────────────────┐                                      │
│         │ Fusion Engine  │   Track Correlation + Dedup          │
│         │ (RWMutex)      │   Freshest Data Wins                │
│         └────────┬───────┘                                      │
│                  ▼                                              │
│         ┌────────────────┐                                      │
│         │ Emergency      │   Squawk 7500/7600/7700             │
│         │ Anomaly Engine │   Vertical Speed Anomalies          │
│         └────────┬───────┘                                      │
│                  ▼                                              │
│         ┌────────────────┐                                      │
│         │ WebSocket Srv  │   10 ticks/sec egress               │
│         │ (/ws)          │                                      │
│         └────────┬───────┘                                      │
│                  │                                              │
└──────────────────┼──────────────────────────────────────────────┘
                   ▼
┌─────────────────────────────────────────────────────────────────┐
│                     AEGIS C2 INTERFACE                           │
├─────────────────────────────────────────────────────────────────┤
│  React + Vite + TypeScript                                      │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │  Zustand Store (WebSocket + AirPicture)                 │    │
│  │  useRef for high-freq updates (no re-renders)           │    │
│  └──────────────┬──────────────────────────────────────────┘    │
│                 ▼                                               │
│  ┌────────────────────────┐  ┌──────────────────────────────┐  │
│  │  react-globe.gl        │  │  shadcn/ui Tactical Sidebar  │  │
│  │  WebGL 3D Globe        │  │  Threat Panel + Stats        │  │
│  └────────────────────────┘  └──────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
```

## Quick Start

```bash
# Backend
go mod tidy
go run ./cmd/aegis

# Frontend
cd web
npm install
npm run dev
```

## Tech Stack

| Layer    | Technology                                      |
|----------|--------------------------------------------------|
| Backend  | Go 1.26, net/http ServeMux, nhooyr.io/websocket |
| Frontend | React, Vite, TypeScript, Tailwind v4, Zustand   |
| Viz      | react-globe.gl (WebGL / Three.js)               |
| UI       | shadcn/ui component primitives                  |

## Data Sources

- [airplanes.live](https://api.airplanes.live/v2/) — ADS-B Exchange v2 schema
- [adsb.fi](https://opendata.adsb.fi/api/v2/) — ADS-B Exchange v2 schema
