import { useState, useMemo, useCallback } from 'react';
import { byTimestampDesc, callTime } from '../lib/format';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useInfiniteHistory, useHistoryErrorCount, usePurgeHistory } from '../hooks/useHistory';
import { useStore } from '../lib/store';
import { Search, Copy, Fingerprint, Globe, Bug, ExternalLink, Plus, Trash2 } from 'lucide-react';
import { colors } from '../lib/theme';
import { DataTable } from '../components/table/DataTable';
import type { Column } from '../components/table/tableFeatures';
import { type CallRecord, isCallOk } from '../lib/types';
import { grpcCodeName, grpcurlCommand } from '../lib/grpc';
import { inspectLink } from '../lib/stub';
import { stashClone } from '../lib/clone';
import { stubFromCall } from '../features/stubs/stubFromCall';
import { CallStatusBadge } from '../components/shared/CallStatusBadge';
import { useDashboard } from '../hooks/useDashboard';
import { copyText, COPY_FAILED } from '../lib/clipboard';
import { useToast } from '../components/shared/Toast';

export function HistoryList() {
  const navigate = useNavigate();
  const toast = useToast();
  const session = useStore((s) => s.session);
  const [sp] = useSearchParams();
  const [search, setSearch] = useState(sp.get('q') || '');
  const [sessionTab, setSessionTab] = useState('all');
  const [statusTab, setStatusTab] = useState<'all' | 'ok' | 'err'>('all');
  // The Errors tab pulls an error-only feed from the server, so it covers ALL
  // errors, not just the ones in already-loaded pages.
  const { data, isLoading, error, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteHistory(100, 10_000, statusTab === 'err');
  const errorTotal = useHistoryErrorCount(10_000).data ?? 0;
  const purge = usePurgeHistory();
  const grpcAddr = useDashboard().data?.grpcAddr;

  const copyGrpcurl = useCallback(async (r: CallRecord) => {
    const ok = await copyText(grpcurlCommand(r, grpcAddr));
    toast.show(ok ? 'grpcurl command copied' : COPY_FAILED);
  }, [grpcAddr, toast]);

  const total = data?.pages[0]?.total ?? 0;
  // Flatten loaded pages and sort newest-first (windows arrive oldest-first).
  const history = useMemo(() => {
    const rows = data?.pages.flatMap((p) => p.data) ?? [];
    return rows.sort(byTimestampDesc);
  }, [data]);

  const filtered = useMemo(() => {
    if (!history) return [];
    return history.filter((h) => {
      if (sessionTab === 'mine' && h.session !== session) return false;
      if (sessionTab === 'global' && h.session) return false;
      if (statusTab === 'ok' && !isCallOk(h)) return false;
      if (statusTab === 'err' && isCallOk(h)) return false;
      if (!search) return true;
      const q = search.toLowerCase();
      return [h.service, h.method, h.stubId, h.error].some((f) => f?.toLowerCase().includes(q));
    });
  }, [history, search, sessionTab, statusTab, session]);

  const tab = (active: boolean): React.CSSProperties => ({
    padding: '5px 11px', fontSize: 12, borderRadius: 'var(--radius-sm)', cursor: 'pointer', whiteSpace: 'nowrap',
    border: 'none', background: active ? 'var(--bg-elevated)' : 'transparent',
    color: active ? 'var(--text)' : 'var(--text-secondary)', fontWeight: active ? 600 : 500,
    boxShadow: active ? 'var(--shadow-sm)' : undefined,
    display: 'inline-flex', alignItems: 'center', gap: 4,
  });

  const inspectCall = (r: CallRecord) => {
    const payload = r.requests?.[0] ?? {};
    navigate(inspectLink({ service: r.service, method: r.method, payload: JSON.stringify(payload) }));
  };

  const columns = useMemo<Column<CallRecord>[]>(() => [
    { id: '_bar', header: '', cell: (info) => (
      <span style={{ display: 'inline-block', width: 3, height: 18, borderRadius: 2, background: isCallOk(info.row.original) ? colors.success : colors.error }} />
    ), size: 6 },
    { id: 'service', header: 'Service', accessorKey: 'service', cell: (info) => <span style={{ fontWeight: 500 }}>{info.getValue() as string}</span> },
    { id: 'method', header: 'Method', accessorKey: 'method' },
    { id: 'stubId', header: 'Stub', accessorKey: 'stubId', cell: (info) => {
      const v = info.getValue() as string;
      return v
        ? <button type="button" onClick={(e) => { e.stopPropagation(); navigate(`/stubs/${v}`); }}
            title={`${v}\nOpen stub`} className="hover-row"
            style={{ font: 'inherit', fontFamily: 'var(--mono)', fontSize: 11, color: 'var(--accent-text)', cursor: 'pointer', padding: '1px 4px', borderRadius: 3, background: 'none', border: 'none', textAlign: 'inherit' }}>{v.slice(0, 8)}</button>
        : <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>no match</span>;
    }},
    { id: 'time', header: 'Time', accessorKey: 'timestamp', cell: (info) => (
      <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>{callTime(info.getValue() as string)}</span>
    ), meta: { hideBelow: 1280 }},
    { id: 'elapsed', header: 'Latency', accessorKey: 'elapsedMs', cell: (info) => {
      const ms = info.getValue() as number | undefined;
      if (ms == null) return <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>—</span>;

      return (
        <span style={{ fontSize: 11, fontFamily: 'var(--mono)', color: ms > 500 ? colors.warning : 'var(--text-secondary)' }}>
          {ms === 0 ? '<1 ms' : `${ms} ms`}
        </span>
      );
    }},
    { id: 'status', header: 'Status', cell: (info) => <CallStatusBadge call={info.row.original} /> },
    { id: 'cp', header: '', cell: (info) => (
      <button onClick={(e) => { e.stopPropagation(); void copyGrpcurl(info.row.original); }}
        className="icon-btn" style={{ width: 24, height: 24 }} title="Copy grpcurl"><Copy size={12} /></button>
    ), size: 30 },
  ], [navigate, copyGrpcurl]);

  return (
    <div className="page-enter history-page">
      <header className="history-heading">
        <h1>History <span style={{ fontSize: 13, color: 'var(--text-muted)', fontWeight: 400 }}>({history.length < total ? `${history.length} of ${total}` : total}{errorTotal > 0 ? ` · ${errorTotal} errors` : ''})</span></h1>
        <p className="page-description">Review recorded calls, inspect payloads, and replay useful requests.</p>
      </header>

      <div className="toolbar history-toolbar">
        <div className="search history-search">
          <Search size={13} />
          <input aria-label="Search call history" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search service, method, stub, error…" className="input" />
        </div>

        <div className="tabs history-tabs">
          <button style={tab(statusTab === 'all')} onClick={() => setStatusTab('all')}>All</button>
          <button style={tab(statusTab === 'ok')} onClick={() => setStatusTab('ok')}>OK</button>
          <button style={tab(statusTab === 'err')} onClick={() => setStatusTab('err')}>
            Errors{errorTotal > 0 && <span style={{ color: colors.error }}>{errorTotal}</span>}
          </button>
        </div>

        {session && (
          <div className="tabs history-tabs" title="History is scoped to the active session on the server; these split its calls from global ones.">
            <button style={tab(sessionTab === 'all')} onClick={() => setSessionTab('all')}>All</button>
            <button style={tab(sessionTab === 'mine')} onClick={() => setSessionTab('mine')}><Fingerprint size={11} /> Mine</button>
            <button style={tab(sessionTab === 'global')} onClick={() => setSessionTab('global')}><Globe size={11} /> Global</button>
          </div>
        )}

        <button
          onClick={() => {
            const scope = session ? `session ${session.slice(0, 16)}` : 'the whole server';
            if (confirm(`Delete recorded calls for ${scope}?`)) purge.mutate();
          }}
          disabled={purge.isPending || total === 0}
          className="btn btn-sm history-clear"
          type="button"
          style={{ marginLeft: 'auto', color: total === 0 ? undefined : colors.error }}
          title={session ? 'Delete this session\'s recorded calls' : 'Delete every recorded call on the server'}
        >
          <Trash2 size={12} /> Clear
        </button>
      </div>
      {session && (
        <div className="history-scope-note" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
          Scoped to session <code style={{ color: 'var(--accent-text)' }}>{session.slice(0, 16)}</code> — the server returns only this session's calls plus global ones.
        </div>
      )}

      <DataTable data={filtered} columns={columns} loading={isLoading} error={!data && error instanceof Error ? error.message : undefined}
        getRowId={(r) => `${r.timestamp}|${r.service}|${r.method}|${r.stubId ?? ''}|${r.code}`}
        emptyMessage="No calls recorded yet"
        renderExpanded={(r: CallRecord) => (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, fontSize: 12 }}>
            <div style={{ color: 'var(--text-muted)', display: 'flex', gap: 14, flexWrap: 'wrap', alignItems: 'center' }}>
              <span>Status: <strong style={{ color: isCallOk(r) ? colors.success : colors.error }}>{isCallOk(r) ? 'OK' : `${grpcCodeName(r.code)} (${r.code})`}</strong></span>
              <span>Session: {r.session ? <code style={{ color: 'var(--accent-text)' }}>{r.session.slice(0, 16)}</code> : <span style={{ color: colors.success }}>Global</span>}</span>
              <span>Stub: {r.stubId ? <button type="button" onClick={() => navigate(`/stubs/${r.stubId}`)} style={{ font: 'inherit', fontFamily: 'var(--mono)', color: 'var(--accent-text)', cursor: 'pointer', background: 'none', border: 'none', padding: 0, textAlign: 'inherit' }}>{r.stubId.slice(0, 12)}</button> : 'no match'}</span>
              <span>{new Date(r.timestamp).toLocaleString()}</span>
            </div>

            {!isCallOk(r) && r.error && (
              <div style={{ padding: '7px 10px', borderRadius: 'var(--radius)', background: 'var(--error-bg)', border: '1px solid color-mix(in srgb, var(--error) 25%, var(--border))', color: colors.error, fontSize: 12, fontFamily: 'var(--mono)', whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                {r.error}
              </div>
            )}

            <div className="history-payloads">
              <div style={{ flex: 1, minWidth: 0 }}>
                <div className="section-title" style={{ marginBottom: 3 }}>Request {(r.requests?.length ?? 0) > 1 ? `(${r.requests!.length} msgs)` : ''}</div>
                <pre className="json-block">{JSON.stringify(r.requests ?? {}, null, 2)}</pre>
              </div>
              <div style={{ flex: 1, minWidth: 0 }}>
                <div className="section-title" style={{ marginBottom: 3 }}>Response {(r.responses?.length ?? 0) > 1 ? `(${r.responses!.length} msgs)` : ''}</div>
                <pre className="json-block">{JSON.stringify(r.responses ?? {}, null, 2)}</pre>
              </div>
            </div>

            {r.responseHeaders && Object.keys(r.responseHeaders).length > 0 && (
              <div>
                <div className="section-title" style={{ marginBottom: 3 }}>Response headers</div>
                <pre className="json-block">{JSON.stringify(r.responseHeaders, null, 2)}</pre>
              </div>
            )}

            <div className="history-call-actions">
              <button onClick={() => inspectCall(r)} className="btn btn-sm"><Bug size={12} /> Inspect this call</button>
              {r.stubId && <button onClick={() => navigate(`/stubs/${r.stubId}`)} className="btn btn-sm"><ExternalLink size={12} /> Open stub</button>}
              <button onClick={() => { stashClone(stubFromCall(r)); navigate('/stubs/create?clone=1'); }} className="btn btn-sm"><Plus size={12} /> Create stub from call</button>
              <button onClick={() => void copyGrpcurl(r)} className="btn btn-sm"><Copy size={12} /> Copy grpcurl</button>
            </div>
          </div>
        )}
      />

      {hasNextPage && (
        <div style={{ display: 'flex', justifyContent: 'center', padding: 4 }}>
          <button onClick={() => fetchNextPage()} disabled={isFetchingNextPage} className="btn btn-sm">
            {isFetchingNextPage ? 'Loading…' : `Load older calls (${total - history.length} more)`}
          </button>
        </div>
      )}
    </div>
  );
}
