import { useAegisStore } from '@/store/aegisStore';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { ScrollArea } from '@/components/ui/scroll-area';
import { Separator } from '@/components/ui/separator';
import { THREAT_COLORS } from '@/types/aircraft';
import type { Aircraft, ThreatLevel } from '@/types/aircraft';

function ThreatBadge({ level }: { level: ThreatLevel }) {
  const colorMap: Record<ThreatLevel, string> = {
    EMERGENCY: 'bg-red-500/20 text-red-400 border-red-500/30',
    WARNING: 'bg-orange-500/20 text-orange-400 border-orange-500/30',
    CAUTION: 'bg-yellow-500/20 text-yellow-400 border-yellow-500/30',
    NORMAL: 'bg-cyan-500/20 text-cyan-400 border-cyan-500/30',
  };

  return (
    <Badge variant="outline" className={`${colorMap[level]} text-[10px] font-mono`}>
      {level}
    </Badge>
  );
}

function TrackCard({ ac }: { ac: Aircraft }) {
  const callsign = (ac.flight || '').trim() || ac.hex.toUpperCase();
  const borderColor = THREAT_COLORS[ac.threat_level] || '#06b6d4';

  return (
    <div
      className="px-3 py-2.5 rounded-lg bg-zinc-900/50 border border-zinc-800/50 hover:border-zinc-700/50 transition-colors"
      style={{
        borderLeftWidth: '3px',
        borderLeftColor: borderColor,
        boxShadow: ac.threat_level === 'EMERGENCY'
          ? `0 0 12px ${borderColor}30, inset 0 0 12px ${borderColor}08`
          : undefined,
      }}
    >
      <div className="flex items-center justify-between mb-1">
        <span className="font-mono text-xs font-bold text-zinc-100 tracking-wider">
          {callsign}
        </span>
        <ThreatBadge level={ac.threat_level} />
      </div>
      <div className="grid grid-cols-2 gap-x-4 gap-y-0.5 font-mono text-[10px] text-zinc-500">
        <div>
          <span className="text-zinc-600">HEX </span>
          <span className="text-zinc-400">{ac.hex.toUpperCase()}</span>
        </div>
        <div>
          <span className="text-zinc-600">SQK </span>
          <span className={ac.squawk === '7700' || ac.squawk === '7500' || ac.squawk === '7600'
            ? 'text-red-400 font-bold' : 'text-zinc-400'}>
            {ac.squawk || '—'}
          </span>
        </div>
        <div>
          <span className="text-zinc-600">ALT </span>
          <span className="text-zinc-400">{ac.alt_baro?.toLocaleString() || '—'} ft</span>
        </div>
        <div>
          <span className="text-zinc-600">SPD </span>
          <span className="text-zinc-400">{ac.gs?.toFixed(0) || '—'} kts</span>
        </div>
        {ac.r && (
          <div>
            <span className="text-zinc-600">REG </span>
            <span className="text-zinc-400">{ac.r}</span>
          </div>
        )}
        {ac.t && (
          <div>
            <span className="text-zinc-600">TYP </span>
            <span className="text-zinc-400">{ac.t}</span>
          </div>
        )}
      </div>
      {ac.mitigation && (
        <div className="mt-1.5 text-[10px] font-mono px-2 py-1 rounded bg-zinc-900/80 border border-zinc-800/50"
          style={{ color: THREAT_COLORS[ac.threat_level] }}>
          {ac.mitigation}
        </div>
      )}
    </div>
  );
}

export default function Sidebar() {
  const emergencyTracks = useAegisStore((s) => s.emergencyTracks);
  const totalTracks = useAegisStore((s) => s.stats?.tracks_total);
  const connected = useAegisStore((s) => s.connected);

  const tracksCount = totalTracks?.toLocaleString() || '—'
  const emergencyCount = emergencyTracks.filter(t => t.threat_level === 'EMERGENCY').length;
  const warningCount = emergencyTracks.filter(t => t.threat_level === 'WARNING').length;
  const cautionCount = emergencyTracks.filter(t => t.threat_level === 'CAUTION').length;

  return (
    <aside
      className="w-[340px] h-full bg-zinc-950 border-r border-zinc-800/50 flex flex-col shrink-0 overflow-hidden"
      id="aegis-sidebar"
    >
      {/* System Status */}
      <div className="p-4 border-b border-zinc-800/40">
        <div className="flex items-center gap-2 mb-3">
          <div className={`w-1.5 h-1.5 rounded-full ${connected ? 'bg-emerald-400' : 'bg-red-500 animate-pulse'}`} />
          <span className="text-[10px] font-mono text-zinc-500 uppercase tracking-widest">
            System Status
          </span>
        </div>

        <div className="grid grid-cols-3 gap-2">
          <Card className="bg-zinc-900/50 border-zinc-800/50">
            <CardContent className="p-2.5 text-center">
              <div className="text-lg font-mono font-bold text-cyan-400 tabular-nums">
                {tracksCount}
              </div>
              <div className="text-[9px] font-mono text-zinc-600 uppercase tracking-wider">
                Tracks
              </div>
            </CardContent>
          </Card>
          <Card className="bg-zinc-900/50 border-zinc-800/50">
            <CardContent className="p-2.5 text-center">
              <div className={`text-lg font-mono font-bold tabular-nums ${emergencyCount > 0 ? 'text-red-400' : 'text-zinc-600'}`}>
                {emergencyCount}
              </div>
              <div className="text-[9px] font-mono text-zinc-600 uppercase tracking-wider">
                Emergency
              </div>
            </CardContent>
          </Card>
          <Card className="bg-zinc-900/50 border-zinc-800/50">
            <CardContent className="p-2.5 text-center">
              <div className={`text-lg font-mono font-bold tabular-nums ${warningCount > 0 ? 'text-orange-400' : 'text-zinc-600'}`}>
                {warningCount + cautionCount}
              </div>
              <div className="text-[9px] font-mono text-zinc-600 uppercase tracking-wider">
                Alerts
              </div>
            </CardContent>
          </Card>
        </div>
      </div>

      <Separator className="bg-zinc-800/40" />

      {/* Threat Panel */}
      <div className="flex-1 flex flex-col min-h-0">
        <CardHeader className="py-3 px-4 shrink-0">
          <CardTitle className="text-[11px] font-mono uppercase tracking-[0.2em] text-zinc-400 flex items-center gap-2">
            <span className={`inline-block w-1.5 h-1.5 rounded-full ${emergencyTracks.length > 0 ? 'bg-red-500 animate-pulse' : 'bg-zinc-700'
              }`} />
            Threat Monitor
            {emergencyTracks.length > 0 && (
              <Badge variant="outline" className="ml-auto bg-red-500/10 text-red-400 border-red-500/30 text-[9px]">
                {emergencyTracks.length}
              </Badge>
            )}
          </CardTitle>
        </CardHeader>

        <ScrollArea className="flex-1 px-4 pb-4 [&::-webkit-scrollbar]:hidden [-ms-overflow-style:none] [scrollbar-width:none]">
          {emergencyTracks.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <div className="w-10 h-10 rounded-full border border-zinc-800 flex items-center justify-center mb-3">
                <svg className="w-5 h-5 text-zinc-700" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5">
                  <path d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
                </svg>
              </div>
              <p className="text-[11px] font-mono text-zinc-600 uppercase tracking-wider">
                No Active Threats
              </p>
              <p className="text-[10px] text-zinc-700 mt-1">
                All tracked aircraft operating normally
              </p>
            </div>
          ) : (
            <div className="space-y-2">
              {emergencyTracks.map((ac) => (
                <TrackCard key={ac.hex} ac={ac} />
              ))}
            </div>
          )}
        </ScrollArea>
      </div>

      {/* Footer */}
      <div className="px-4 py-2.5 border-t border-zinc-800/40 bg-zinc-950">
        <div className="flex items-center justify-between font-mono text-[9px] text-zinc-600">
          <span>AEGIS v1.0</span>
          <span>FUSION ENGINE</span>
        </div>
      </div>
    </aside>
  );
}
