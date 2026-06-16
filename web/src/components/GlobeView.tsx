import { useEffect, useRef, useCallback, useState } from 'react';
import Globe from 'react-globe.gl';
import * as THREE from 'three';
import type { Aircraft, ThreatLevel } from '@/types/aircraft';
import { THREAT_COLORS } from '@/types/aircraft';
import { useAegisStore } from '@/store/aegisStore';

interface GlobePoint {
  lat: number;
  lng: number;
  alt: number;
  color: string;
  track: number;
  label: string;
  threat: ThreatLevel;
  hex: string;
}

// ── Shared GPU resources (created once, reused by all aircraft) ──────────────

// Single triangle geometry: 3 vertices, nose pointing up (+Y)
let cachedGeometry: THREE.BufferGeometry | null = null;
function getTriangleGeometry(): THREE.BufferGeometry {
  if (!cachedGeometry) {
    const vertices = new Float32Array([
      0.0, 1.0, 0.0,   // nose (top)
      -0.6, -0.8, 0.0,   // bottom-left
      0.6, -0.8, 0.0,   // bottom-right
    ]);
    cachedGeometry = new THREE.BufferGeometry();
    cachedGeometry.setAttribute('position', new THREE.BufferAttribute(vertices, 3));
    cachedGeometry.computeVertexNormals();
  }
  return cachedGeometry;
}

// Cache one material per color string
const materialCache = new Map<string, THREE.MeshBasicMaterial>();
function getMaterial(color: string): THREE.MeshBasicMaterial {
  let mat = materialCache.get(color);
  if (!mat) {
    mat = new THREE.MeshBasicMaterial({
      color: new THREE.Color(color),
      side: THREE.DoubleSide,
      depthWrite: false,
    });
    materialCache.set(color, mat);
  }
  return mat;
}

// ── Data mapping ─────────────────────────────────────────────────────────────

function aircraftToPoint(ac: Aircraft): GlobePoint {
  const callsign = (ac.flight || '').trim() || ac.hex;
  return {
    lat: ac.lat || 0,
    lng: ac.lon || 0,
    alt: Math.max((ac.alt_baro || 0) / 1000000, 0.001),
    color: THREAT_COLORS[ac.threat_level] || THREAT_COLORS.NORMAL,
    track: ac.track || 0,
    label: `<div style="
      background: rgba(9,9,11,0.92);
      border: 1px solid ${THREAT_COLORS[ac.threat_level] || '#06b6d4'};
      border-radius: 6px;
      padding: 8px 12px;
      font-family: 'JetBrains Mono', monospace;
      font-size: 11px;
      color: #fafafa;
      min-width: 180px;
      backdrop-filter: blur(8px);
      box-shadow: 0 0 15px ${THREAT_COLORS[ac.threat_level] || '#06b6d4'}40;
    ">
      <div style="color: ${THREAT_COLORS[ac.threat_level]}; font-weight: 700; font-size: 13px; margin-bottom: 4px;">
        ✈ ${callsign}
      </div>
      <div style="color: #a1a1aa;">HEX: ${ac.hex.toUpperCase()}</div>
      <div>ALT: ${ac.alt_baro?.toLocaleString() || '—'} ft</div>
      <div>SPD: ${ac.gs?.toFixed(0) || '—'} kts</div>
      <div>HDG: ${ac.track?.toFixed(0) || '—'}°</div>
      <div>SQK: ${ac.squawk || '—'}</div>
      ${ac.threat_level !== 'NORMAL' ? `<div style="color: ${THREAT_COLORS[ac.threat_level]}; margin-top: 4px; font-weight: 600;">⚠ ${ac.threat_level}</div>` : ''}
    </div>`,
    threat: ac.threat_level,
    hex: ac.hex,
  };
}

// ── Component ────────────────────────────────────────────────────────────────

export default function GlobeView() {
  const globeRef = useRef<any>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const [dimensions, setDimensions] = useState({ width: 0, height: 0 });
  const airPicture = useAegisStore((s) => s.airPicture);

  useEffect(() => {
    if (!containerRef.current) return;
    const observer = new ResizeObserver((entries) => {
      const { width, height } = entries[0].contentRect;
      setDimensions({ width, height });
    });
    observer.observe(containerRef.current);
    return () => observer.disconnect();
  }, []);

  const pointsRef = useRef<GlobePoint[]>([]);
  const [renderedPoints, setRenderedPoints] = useState<GlobePoint[]>([]);
  const animFrameRef = useRef<number>(0);
  const lastUpdateRef = useRef<number>(0);

  // Convert air picture to globe points — store in ref to avoid re-renders
  useEffect(() => {
    const points: GlobePoint[] = [];
    for (const ac of airPicture.values()) {
      if (ac.lat && ac.lon) {
        points.push(aircraftToPoint(ac));
      }
    }
    pointsRef.current = points;
  }, [airPicture]);

  // Sync ref data to rendered state on animation frames (throttled to ~30fps)
  const syncToGlobe = useCallback(() => {
    const now = performance.now();
    if (now - lastUpdateRef.current > 33) {
      setRenderedPoints(pointsRef.current);
      lastUpdateRef.current = now;
    }
    animFrameRef.current = requestAnimationFrame(syncToGlobe);
  }, []);

  useEffect(() => {
    animFrameRef.current = requestAnimationFrame(syncToGlobe);
    return () => cancelAnimationFrame(animFrameRef.current);
  }, [syncToGlobe]);

  // Factory: create a Three.js mesh for each aircraft
  const createObject = useCallback((d: object) => {
    const point = d as GlobePoint;
    const geo = getTriangleGeometry();
    const mat = getMaterial(point.color);
    const mesh = new THREE.Mesh(geo, mat);

    const scale = 0.13;
    mesh.scale.set(scale, scale, scale);

    // Rotate triangle so nose points in the track direction
    // The triangle's nose points along +Y. Z-rotation is counter-clockwise,
    // so we negate the track (which is clockwise from north).
    mesh.rotation.z = -(point.track * Math.PI) / 180;

    return mesh;
  }, []);

  // Update: adjust heading and color on existing meshes without recreating them
  const updateObject = useCallback((obj: object, d: object) => {
    const point = d as GlobePoint;
    const mesh = obj as THREE.Mesh;

    // Update material if color changed
    const mat = getMaterial(point.color);
    if (mesh.material !== mat) {
      mesh.material = mat;
    }

    // Update heading rotation
    mesh.rotation.z = -(point.track * Math.PI) / 180;
  }, []);

  // Configure globe on mount
  useEffect(() => {
    const globe = globeRef.current;
    if (!globe) return;

    globe.pointOfView({ lat: 39.8, lng: -98.6, altitude: 0.8 }, 0);

    const controls = globe.controls();
    if (controls) {
      controls.autoRotate = false;
      controls.autoRotateSpeed = 0.3;
      controls.enableDamping = true;
      controls.dampingFactor = 0.1;
    }

    const scene = globe.scene();
    if (scene) {
      scene.background = null;
    }
  }, []);

  return (
    <div ref={containerRef} className="relative w-full h-full overflow-hidden" id="globe-container">
      {/* @ts-ignore — objectsData layer props exist at runtime but some are missing from .d.ts */}
      <Globe
        ref={globeRef}
        globeImageUrl="//unpkg.com/three-globe/example/img/earth-night.jpg"
        bumpImageUrl="//unpkg.com/three-globe/example/img/earth-topology.png"
        backgroundImageUrl=""
        showAtmosphere={true}
        atmosphereColor="#06b6d4"
        atmosphereAltitude={0.15}
        objectsData={renderedPoints}
        objectLat="lat"
        objectLng="lng"
        objectAltitude="alt"
        objectThreeObject={createObject}
        // @ts-ignore
        objectThreeObjectUpdate={updateObject}
        objectLabel="label"
        width={dimensions.width || undefined}
        height={dimensions.height || undefined}
      />

      {/* Scanline overlay effect */}
      <div
        className="absolute inset-0 pointer-events-none"
        style={{
          background: 'repeating-linear-gradient(0deg, transparent, transparent 2px, rgba(6, 182, 212, 0.015) 2px, rgba(6, 182, 212, 0.015) 4px)',
          mixBlendMode: 'screen',
        }}
      />

      {/* Vignette */}
      <div
        className="absolute inset-0 pointer-events-none"
        style={{
          background: 'radial-gradient(ellipse at center, transparent 50%, rgba(9,9,11,0.8) 100%)',
        }}
      />

      {/* Track count HUD */}
      <div className="absolute bottom-4 left-4 font-mono text-xs text-cyan-400/70">
        TRACKS: {renderedPoints.length}
      </div>
    </div>
  );
}
