import { useAegisStore } from '@/store/aegisStore';

export default function StatsPanel() {
  const stats = useAegisStore((s) => s.stats);
  const connected = useAegisStore((s) => s.connected);
  const airPicture = useAegisStore((s) => s.airPicture);

  if (!stats) return null;

  const lastUpdate = stats.last_update_time
    ? new Date(stats.last_update_time * 1000).toISOString().slice(11, 19) + 'Z'
    : '—';

  return (
    <div
      className="absolute bottom-4 right-4 z-30 font-mono"
      id="aegis-stats-panel"
    >
      <div className="bg-zinc-950/90 backdrop-blur-md border border-zinc-800/50 rounded-lg p-3 min-w-[200px]"
        style={{ boxShadow: '0 0 20px rgba(0,0,0,0.5)' }}>
        {/* Title */}
        <div className="text-[9px] uppercase tracking-[0.2em] text-zinc-500 mb-2 flex items-center gap-1.5">
          <div className={`w-1 h-1 rounded-full ${connected ? 'bg-cyan-400' : 'bg-red-500'}`} />
          Engine Telemetry
        </div>

        {/* Stats grid */}
        <div className="space-y-1.5">
          <StatRow label="TOTAL" value={airPicture.size.toLocaleString()} color="text-cyan-400" />
          <StatRow label="FUSED" value={stats.tracks_updated.toLocaleString()} color="text-emerald-400" />
          <StatRow label="NEW" value={stats.tracks_new.toLocaleString()} color="text-blue-400" />
          <StatRow label="DROP" value={(stats.tracks_dropped ?? 0).toLocaleString()} color="text-zinc-500" />
          <div className="h-px bg-zinc-800/50 my-1" />
          <StatRow
            label="ALERT"
            value={stats.emergency_count.toString()}
            color={stats.emergency_count > 0 ? 'text-red-400' : 'text-zinc-600'}
            pulse={stats.emergency_count > 0}
          />
          <StatRow label="SYNC" value={lastUpdate} color="text-zinc-400" />
        </div>
      </div>
    </div>
  );
}

function StatRow({
  label,
  value,
  color,
  pulse = false,
}: {
  label: string;
  value: string;
  color: string;
  pulse?: boolean;
}) {
  return (
    <div className="flex items-center justify-between text-[10px]">
      <span className="text-zinc-600 tracking-wider">{label}</span>
      <span className={`${color} tabular-nums ${pulse ? 'animate-pulse' : ''}`}>
        {value}
      </span>
    </div>
  );
}
