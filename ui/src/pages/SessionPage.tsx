import { useNavigate } from 'react-router-dom';
import { useMemo } from 'react';
import { useStore } from '../lib/store';
import { useSessions, usePurgeSession } from '../hooks/useSessions';
import { sessionOptions } from '../components/layout/sessionList';
import { useStubs } from '../hooks/useStubs';
import { colors } from '../lib/theme';
import { Fingerprint, Globe, Plus, Copy, History, ListOrdered, ShieldCheck, Trash2 } from 'lucide-react';
import { useToast } from '../components/shared/Toast';
import { copyText, COPY_FAILED } from '../lib/clipboard';
import { newSessionId } from '../lib/ids';

export function SessionPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const session = useStore((s) => s.session);
  const setSession = useStore((s) => s.setSession);
  const trackSession = useStore((s) => s.trackSession);
  const recent = useStore((s) => s.recentSessions);
  const { data: backend } = useSessions();
  const { data: stubs } = useStubs();
  const purge = usePurgeSession();

  // Session-scoped stub counts (stub.session === id).
  const stubCount = useMemo(() => {
    const m: Record<string, number> = {};
    for (const s of stubs ?? []) if (s.session) m[s.session] = (m[s.session] ?? 0) + 1;
    return m;
  }, [stubs]);

  // Union of local recent + server-reported sessions, de-duplicated.
  const all = sessionOptions(recent ?? [], backend?.sessions ?? [], session, Number.MAX_SAFE_INTEGER);

  const activate = (s: string) => { setSession(s); trackSession(s); };
  const newSession = () => { const id = newSessionId(); activate(id); toast.show(`Switched to ${id}`); };
  const copy = async (s: string) => { toast.show(await copyText(s) ? 'Copied session ID' : COPY_FAILED); };

  return (
    <div className="page-enter session-page">
      <header className="session-heading">
        <h1>Session Scope</h1>
        <p className="page-description">Switch request scope and manage recent or server-seen sessions.</p>
      </header>

      {/* What a session affects */}
      <div className="session-scope-note">
        <ShieldCheck size={16} style={{ color: colors.accent, flexShrink: 0, marginTop: 1 }} />
        <span>
          The active session sends an <code>X-Gripmock-Session</code> header on every UI request. What you
          <strong> do</strong> is scoped by it: stubs you create belong to the session, a purge clears only that session,
          and <strong>Inspect</strong> and <strong>Verify</strong> answer as a call carrying that header would.
          Listings are not filtered — the stub list and <strong>History</strong> show global entries and every session's,
          whichever scope is active.
        </span>
      </div>

      {/* Active scope */}
      <div className="card session-active-card">
        <div className="card-header">Active scope</div>
        <div className="card-body session-active-body">
          <div className="session-active-identity">
            {session
              ? <><Fingerprint size={16} style={{ color: colors.accent }} /><code className="session-active-id" style={{ color: 'var(--accent-text)', fontSize: 13 }}>{session}</code>
                  <button type="button" className="icon-btn session-copy-active" onClick={() => void copy(session)} aria-label="Copy active session ID" title="Copy active session ID"><Copy size={13} /></button></>
              : <><Globe size={16} style={{ color: colors.success }} /><span style={{ color: colors.success, fontWeight: 600 }}>Global (no session)</span></>}
          </div>
          <div className="session-active-spacer" />
          <div className="session-active-actions">
            {session && <button type="button" className="btn btn-sm session-action" onClick={() => setSession(null)}><Globe size={13} /> Use Global</button>}
            <button type="button" className="btn btn-sm btn-primary session-action" onClick={newSession}><Plus size={13} /> New session</button>
          </div>
        </div>
        {session && (
          <div className="session-scoped-links">
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => navigate('/history')}><History size={12} /> History in this scope</button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => navigate('/stubs')}><ListOrdered size={12} /> Stubs in this scope</button>
          </div>
        )}
      </div>

      {/* Known sessions */}
      <div className="card session-known-card">
        <div className="card-header session-known-heading"><span>Known sessions</span><span className="badge">{all.length}</span></div>
        <div className="session-known-body" data-empty={all.length === 0}>
          {all.length === 0
            ? <div className="empty session-empty">
                <Globe size={24} />
                <span>No sessions yet. Create one above, or they appear when gRPC calls carry an <code>X-Gripmock-Session</code> header.</span>
              </div>
            : <div className="session-list">
                {all.map((s) => {
                  const active = session === s;
                  return (
                    <span key={s} className="hover-row session-pill" data-active={active}>
                      <button type="button" onClick={() => activate(s)} title="Activate" aria-pressed={active} className="session-activate">{s}</button>
                      {active && <span className="badge session-current-badge">Active</span>}
                      {stubCount[s] > 0 && <span className="badge" style={{ background: 'var(--bg-tertiary)', color: 'var(--text-secondary)' }} title="session-scoped stubs">{stubCount[s]}</span>}
                      <button type="button" className="icon-btn session-icon-action" onClick={() => void copy(s)} aria-label={`Copy session ID ${s}`} title="Copy"><Copy size={12} /></button>
                      <button
                        type="button"
                        className="icon-btn session-icon-action"
                        style={{ color: colors.error }}
                        disabled={purge.isPending}
                        onClick={() => {
                          if (!confirm(`Delete every stub and recorded call of session ${s}?`)) return;
                          purge.mutate(s, {
                            onSuccess: () => toast.show(`Session ${s} cleared`),
                            onError: (e) => toast.show(`Could not clear ${s}: ${(e as Error).message}`),
                          });
                        }}
                        aria-label={`Delete stubs and calls for session ${s}`}
                        title="Delete this session's stubs and calls"
                      ><Trash2 size={11} /></button>
                    </span>
                  );
                })}
              </div>}
        </div>
      </div>
    </div>
  );
}
