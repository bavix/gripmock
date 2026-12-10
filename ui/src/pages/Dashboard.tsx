import { useNavigate } from 'react-router-dom';
import { byTimestampDesc, versionLabel } from '../lib/format';
import { useMemo, lazy, Suspense } from 'react';
import { useDashboard } from '../hooks/useDashboard';
import { useRecentHistory } from '../hooks/useHistory';
import { useCopy } from '../hooks/useCopy';
import { latencyStats } from '../features/dashboard/buckets';

// Charts are code-split (vendor-charts chunk) and only load on the dashboard.
const CallsTrend = lazy(() => import('../features/dashboard/CallsTrend'));
const CoverageDonut = lazy(() => import('../features/dashboard/CoverageDonut'));
import { getApiUrl } from '../lib/api';
import { colors } from '../lib/theme';
import { dialableAddr } from '../lib/grpc';
import {
  History, AlertTriangle, Layers, Clock, Plus, Search, CheckCircle2, ShieldCheck, Copy,
  WifiOff, RefreshCw, FlaskConical, Cpu, ArrowRight, Timer,
} from 'lucide-react';
import { isCallOk, type CallRecord } from '../lib/types';
import { CallStatusBadge } from '../components/shared/CallStatusBadge';


function MetaItem({ icon: Icon, label, value }: Readonly<{ icon: typeof Clock; label: string; value: string }>) {
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 7, minWidth: 0 }}>
      <Icon size={14} style={{ color: 'var(--text-muted)', flexShrink: 0 }} />
      <div style={{ minWidth: 0 }}>
        <div style={{ fontSize: 10, color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.4px', lineHeight: 1.2 }}>{label}</div>
        <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', fontWeight: 500, whiteSpace: 'nowrap' }}>{value}</div>
      </div>
    </div>
  );
}

// Compact uptime: "45s" / "12m" / "3h 20m" / "2d 4h".
function fmtUptime(sec: number): string {
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60) % 60, h = Math.floor(sec / 3600) % 24, d = Math.floor(sec / 86400);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

function Endpoint({ proto, addr }: Readonly<{ proto: string; addr: string }>) {
  const { copied, failed, copy } = useCopy();
  // 0.0.0.0/empty host is not dialable from a browser — show localhost.
  const shown = dialableAddr(addr);
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
      <span style={{ fontSize: 10.5, color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.4px' }}>{proto}</span>
      <button type="button" onClick={() => void copy(shown)} title={failed ? 'Copy failed — select the address and copy manually' : 'Click to copy'}
        style={{ display: 'inline-flex', alignItems: 'center', gap: 5, cursor: 'pointer', fontFamily: 'var(--mono)', fontSize: 12, fontWeight: 600, color: 'var(--text)', background: 'var(--bg-tertiary)', border: 'none', padding: '2px 8px', borderRadius: 4, userSelect: 'all', textAlign: 'inherit' }}>
        {shown}
        {copied && <CheckCircle2 size={11} style={{ color: colors.success }} />}
        {failed && <AlertTriangle size={11} style={{ color: colors.error }} />}
        {!copied && !failed && <Copy size={10} style={{ color: 'var(--text-muted)' }} />}
      </button>
    </span>
  );
}

function LatencyStat({ label, value, warn }: Readonly<{ label: string; value: number; warn?: boolean }>) {
  return (
    <span style={{ display: 'inline-flex', alignItems: 'baseline', gap: 5 }}>
      <span style={{ fontSize: 10.5, color: 'var(--text-muted)', textTransform: 'uppercase', letterSpacing: '0.4px' }}>{label}</span>
      <span style={{ fontSize: 15, fontWeight: 700, color: warn ? colors.warning : 'var(--text)' }}>{value === 0 ? '<1' : value}<span style={{ fontSize: 10.5, fontWeight: 500, color: 'var(--text-muted)', marginLeft: 1 }}>ms</span></span>
    </span>
  );
}

function ago(ts: string): string {
  const s = Math.max(0, Math.floor((Date.now() - new Date(ts).getTime()) / 1000));
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 86400) return `${Math.floor(s / 3600)}h`;
  return `${Math.floor(s / 86400)}d`;
}

export function Dashboard() {
  const navigate = useNavigate();
  const { data: dash, isLoading, error, refetch } = useDashboard();
  // Bounded server-side feeds on the same 15s cadence: 18 rows for the feed,
  // 500 recent records for the trend chart.
  const { data: history } = useRecentHistory(18, 15_000);
  const { data: trendHistory } = useRecentHistory(500, 15_000);

  const liveFeed = useMemo(() => {
    if (!history) return [];
    return [...history].sort(byTimestampDesc);
  }, [history]);

  // Method coverage now comes from the server (scales to thousands of stubs;
  // no full-stub fetch on the client).
  const coverage = { covered: dash?.coveredMethods ?? 0, total: dash?.totalMethods ?? 0 };

  const latency = useMemo(() => latencyStats(trendHistory ?? []), [trendHistory]);

  if (isLoading) {
    return (
      <div className="page-enter dashboard-layout" role="status" aria-label="Loading dashboard" aria-busy="true">
        <div className="dashboard-status dashboard-skeleton" />
        <div className="dashboard-metrics dashboard-skeleton" />
        <div className="dashboard-panels"><div className="dashboard-chart-skeleton" /><div className="dashboard-chart-skeleton" /></div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="empty" style={{ paddingTop: 70 }}>
        <WifiOff size={40} />
        <h2>Server not reachable</h2>
        <p style={{ maxWidth: 380, lineHeight: 1.6, margin: 0 }}>
          The GripMock API is not responding at <code style={{ background: 'var(--bg-tertiary)', padding: '1px 6px', borderRadius: 3 }}>{getApiUrl()}</code>
        </p>
        <div style={{ display: 'flex', gap: 8, marginTop: 4 }}>
          <button onClick={() => refetch()} className="btn btn-primary"><RefreshCw size={13} /> Retry</button>
          <button onClick={() => window.location.reload()} className="btn">Reload</button>
        </div>
      </div>
    );
  }

  if (!dash) return null;

  const uptime = fmtUptime(dash.uptimeSeconds);
  const usedPct = dash.totalStubs > 0 ? Math.round((dash.usedStubs / dash.totalStubs) * 100) : 0;
  const vlabel = versionLabel(dash.version);

  return (
    <div className="page-enter dashboard-layout">
      <section className="dashboard-status" aria-label="Server status">
        <div className="dashboard-status-main">
          <div className="dashboard-identity">
            <FlaskConical size={20} aria-hidden="true" />
            <h1>GripMock</h1>
            <span className="dashboard-version">{vlabel}</span>
          </div>
          <div className="dashboard-readiness">
            <span className={`status-indicator ${dash.ready ? 'is-ready' : 'is-error'}`} aria-hidden="true" />
            <strong>{dash.ready ? 'Operational' : 'Degraded'}</strong>
            <span>gRPC mock server</span>
          </div>
          <div className="dashboard-endpoints">
            <h2>Endpoints</h2>
            {dash.grpcAddr && <Endpoint proto="gRPC" addr={dash.grpcAddr} />}
            {dash.gatewayAddr && <Endpoint proto="ConnectRPC" addr={dash.gatewayAddr} />}
            {dash.gatewayAddr && <Endpoint proto="gRPC-Web" addr={dash.gatewayAddr} />}
            {dash.httpAddr && <Endpoint proto="HTTP / REST" addr={dash.httpAddr} />}
          </div>
          <div className="dashboard-meta">
            <MetaItem icon={Clock} label="Uptime" value={uptime} />
            <MetaItem icon={FlaskConical} label="Runtime" value={dash.goVersion.replace(/^go/, 'Go ')} />
            <MetaItem icon={Cpu} label="Platform" value={`${dash.goos}/${dash.goarch} · ${dash.numCPU} CPU`} />
            <MetaItem icon={History} label="Started" value={new Date(dash.startedAt).toLocaleString()} />
          </div>
        </div>
        <nav className="dashboard-actions" aria-label="Primary actions">
          <button onClick={() => navigate('/stubs/create')} className="btn btn-primary"><Plus size={15} /> New stub</button>
          <button onClick={() => navigate('/inspect')} className="btn"><Search size={15} /> Inspect matching</button>
          <button onClick={() => navigate('/verify')} className="btn"><ShieldCheck size={15} /> Verify calls</button>
          <button onClick={() => navigate('/services')} className="btn"><Layers size={15} /> Browse services</button>
        </nav>
      </section>

      {!dash.historyEnabled && (
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '9px 14px', borderRadius: 'var(--radius)', border: '1px solid color-mix(in srgb, var(--warning) 25%, var(--border))', background: 'var(--warning-bg)', color: colors.warning, fontSize: 12.5 }}>
          <AlertTriangle size={15} /> Call history is disabled — History, the live feed and Verify have no data. Enable with <code>HISTORY_ENABLED=true</code>.
        </div>
      )}

      <section className="dashboard-metrics" aria-label="Workspace overview">
        <button type="button" className="dashboard-metric" onClick={() => navigate('/services')}><span>Services</span><strong>{dash.totalServices}</strong></button>
        <div className="dashboard-metric-group">
          <button type="button" className="dashboard-metric" onClick={() => navigate('/stubs')}><span>Stubs</span><strong>{dash.totalStubs}</strong></button>
          <div className="dashboard-metric-links"><button onClick={() => navigate('/stubs/used')}>Used {dash.usedStubs}</button><button onClick={() => navigate('/stubs/unused')}>Unused {dash.unusedStubs}</button></div>
        </div>
        <button type="button" className="dashboard-metric" onClick={() => navigate('/history')}><span>Calls</span><strong>{dash.totalHistory}<small> · {dash.historyErrors} errors</small></strong></button>
        <button type="button" className="dashboard-metric" onClick={() => navigate('/session')}><span>Sessions</span><strong>{dash.totalSessions}</strong></button>
        <button type="button" className="dashboard-metric" onClick={() => navigate('/descriptors')}><span>Descriptors</span><strong>{dash.runtimeDescriptors}</strong></button>
      </section>

      {dash.totalStubs > 0 && (
        <div className="dashboard-usage">
          <span style={{ fontSize: 12.5, fontWeight: 600 }}>Stub usage</span>
          <div style={{ flex: 1, height: 8, borderRadius: 999, background: 'var(--bg-tertiary)', overflow: 'hidden' }}>
            <div style={{ width: `${usedPct}%`, height: '100%', borderRadius: 999, background: usedPct > 80 ? colors.warning : colors.success, transition: 'width 0.3s' }} />
          </div>
          <span style={{ fontSize: 12.5, color: 'var(--text-muted)' }}><strong style={{ color: 'var(--text)' }}>{dash.usedStubs}</strong>/{dash.totalStubs} used · {usedPct}%</span>
        </div>
      )}

      {dash.historyEnabled && latency.count > 0 && (
        <div className="dashboard-usage dashboard-latency">
          <span className="dashboard-usage-title"><Timer size={14} /> Response time</span>
          <LatencyStat label="avg" value={latency.avg} />
          <LatencyStat label="p95" value={latency.p95} warn={latency.p95 > 500} />
          <LatencyStat label="max" value={latency.max} warn={latency.max > 1000} />
          <span className="dashboard-latency-note">over last {latency.count} timed calls</span>
        </div>
      )}

      {dash.historyEnabled && (
        <div className="dashboard-panels dashboard-activity-panels">
          <Suspense fallback={<div className="dashboard-chart-skeleton" />}>
            <CallsTrend records={trendHistory ?? []} />
          </Suspense>
          <CallActivity liveFeed={liveFeed} historyEnabled={dash.historyEnabled} navigate={navigate} />
        </div>
      )}

      {!dash.historyEnabled && <CallActivity liveFeed={liveFeed} historyEnabled={false} navigate={navigate} />}

      {dash.historyEnabled && (
        <div className="dashboard-coverage">
          <Suspense fallback={<div className="dashboard-chart-skeleton" />}>
            <CoverageDonut covered={coverage.covered} total={coverage.total} />
          </Suspense>
        </div>
      )}
    </div>
  );
}

function CallActivity({ liveFeed, historyEnabled, navigate }: {
  liveFeed: CallRecord[];
  historyEnabled: boolean;
  navigate: ReturnType<typeof useNavigate>;
}) {
  return (
    <section className="card" aria-label="Call activity">
        <h2 className="card-header" style={{ display: 'flex', alignItems: 'center' }}>
          <span style={{ flex: 1 }}>Latest calls</span>
          {liveFeed.length > 0 && <button onClick={() => navigate('/history')} className="btn btn-ghost btn-sm" style={{ textTransform: 'none', letterSpacing: 0 }}>All history <ArrowRight size={12} /></button>}
        </h2>
        <div style={{ maxHeight: 320, overflow: 'auto' }}>
          {liveFeed.length === 0 && (
            <div className="empty" style={{ padding: 32 }}>
              <History size={26} />
              <span>{historyEnabled ? 'No calls yet — send a gRPC request to see it here.' : 'History is disabled.'}</span>
            </div>
          )}
          {liveFeed.map((call, i) => {
            const ok = isCallOk(call);
            return (
              <button type="button" key={i} onClick={() => call.stubId ? navigate(`/stubs/${call.stubId}`) : navigate('/history')} className="hover-row"
                style={{ display: 'flex', alignItems: 'center', gap: 10, padding: '8px 14px', font: 'inherit', fontSize: 12.5, color: 'inherit', textAlign: 'inherit', width: '100%', background: 'none', border: 'none', borderBottom: '1px solid var(--border)', borderLeft: `3px solid ${ok ? colors.success : colors.error}` }}>
                <CallStatusBadge call={call} style={{ minWidth: 34, justifyContent: 'center' }} />
                <span style={{ fontWeight: 500, flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  <span style={{ color: 'var(--text-muted)' }}>{call.service}/</span>{call.method}
                </span>
                {call.stubId
                  ? <code style={{ fontSize: 11, color: 'var(--accent-text)' }}>{call.stubId.slice(0, 8)}</code>
                  : <span style={{ fontSize: 11, color: colors.error }}>no match</span>}
                {call.elapsedMs != null && (
                  <span style={{ fontSize: 10.5, fontFamily: 'var(--mono)', color: call.elapsedMs > 500 ? colors.warning : 'var(--text-muted)', minWidth: 40, textAlign: 'right' }}>{call.elapsedMs}ms</span>
                )}
                <span style={{ fontSize: 11, color: 'var(--text-muted)', minWidth: 26, textAlign: 'right' }}>{ago(call.timestamp)}</span>
              </button>
            );
          })}
      </div>
    </section>
  );
}
