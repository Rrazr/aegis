import { useEffect, useState } from 'react';
import { useAegisStore } from '@/store/aegisStore';

export default function Header() {
  const connected = useAegisStore((s) => s.connected);
  const stats = useAegisStore((s) => s.stats);
  const [utc, setUtc] = useState(new Date().toISOString());

  useEffect(() => {
    const interval = setInterval(() => {
      setUtc(new Date().toISOString());
    }, 1000);
    return () => clearInterval(interval);
  }, []);

  const utcDate = utc.slice(0, 10);
  const utcTime = utc.slice(11, 19);

  const formatUptime = (seconds: number) => {
    const h = Math.floor(seconds / 3600);
    const m = Math.floor((seconds % 3600) / 60);
    return `${h}h ${m}m`;
  };

  return (
    <header className="h-14 flex items-center justify-between px-6 border-b border-zinc-800/50 bg-zinc-950/80 backdrop-blur-sm z-50 shrink-0"
      id="aegis-header">
      {/* Left: Title */}
      <div className="flex items-center gap-4">
        <div className="flex items-center gap-2">
          {/* Shield icon */}
          <svg
            className="w-7 h-7 text-cyan-400"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
          >
            <path d="M12 2l8 4v6c0 5.5-3.8 10.7-8 12-4.2-1.3-8-6.5-8-12V6l8-4z" />
            <path d="M12 8v4M12 16h.01" strokeLinecap="round" />
          </svg>
          <div>
            <h1 className="text-sm font-bold tracking-[0.3em] text-cyan-400 leading-none">
              AEGIS
            </h1>
            <p className="text-[9px] tracking-[0.15em] text-zinc-500 font-mono uppercase leading-none mt-0.5">
              C2 Sensor Fusion Engine
            </p>
          </div>
        </div>
      </div>

      {/* Center: Stats ticker */}
      <div className="hidden md:flex items-center gap-6 font-mono text-[11px] text-zinc-400">
        <div className="flex items-center gap-1.5">
          <span className="text-zinc-600">SRC</span>
          <span className="text-zinc-200 tabular-nums">
            {stats?.source_count || '0'}/2
          </span>
        </div>
        <div className="w-px h-3 bg-zinc-800" />
        <div className="flex items-center gap-1.5">
          <span className="text-zinc-600">LAT</span>
          <span className="text-emerald-400 tabular-nums">
            {stats?.last_update_time ? Math.max(0, Math.floor(Date.now() / 1000 - stats.last_update_time)) : '0'}s
          </span>
        </div>
        <div className="w-px h-3 bg-zinc-800" />
        <div className="flex items-center gap-1.5">
          <span className="text-zinc-600">DRP</span>
          <span className="text-cyan-400 tabular-nums">
            {stats ? (stats.rolling_drop_rate * 100).toFixed(1) : '0.0'}%
          </span>
        </div>
        <div className="w-px h-3 bg-zinc-800" />
        <div className="flex items-center gap-1.5">
          <span className="text-zinc-600">UPT</span>
          <span className="text-zinc-200 tabular-nums">
            {stats?.server_start_time ? formatUptime(Math.max(0, Math.floor(Date.now() / 1000 - stats.server_start_time))) : '—'}
          </span>
        </div>
      </div>

      {/* Right: Clock + Status */}
      <div className="flex items-center gap-4">
        {/* UTC Clock */}
        <div className="font-mono text-right">
          <div className="text-[10px] text-zinc-500 tracking-wider">{utcDate}</div>
          <div className="text-sm text-zinc-200 tabular-nums tracking-wider font-bold">{utcTime}Z</div>
        </div>

        {/* Connection status */}
        <div className="flex items-center gap-2">
          <div
            className={`w-2 h-2 rounded-full ${
              connected
                ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.6)]'
                : 'bg-red-500 shadow-[0_0_8px_rgba(239,68,68,0.6)] animate-pulse'
            }`}
          />
          <span className="text-[10px] font-mono text-zinc-500 uppercase tracking-wider">
            {connected ? 'ONLINE' : 'OFFLINE'}
          </span>
        </div>
      </div>
    </header>
  );
}
