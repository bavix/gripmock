import { useState, useMemo } from 'react';
import { byTimestampDesc, callTime } from '../lib/format';
import { useSearchParams, useNavigate } from 'react-router-dom';
import { MethodSelect } from '../components/shared/MethodSelect';
import { useVerify } from '../hooks/useVerify';
import { useScopedHistory } from '../hooks/useHistory';
import { useDashboard } from '../hooks/useDashboard';
import { AlertTriangle } from 'lucide-react';
import type { ApiError } from '../lib/api';
import { type CallRecord, isCallOk } from '../lib/types';
import { useStore } from '../lib/store';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { Fingerprint, Globe, RotateCcw, ExternalLink } from 'lucide-react';
import { colors } from '../lib/theme';

const PRESETS = [1, 5, 10, 50, 100];

type VerifyOutcome = { ok: boolean; msg: string; expected?: number; actual?: number };

function presetBtn(n: number, count: number): React.CSSProperties {
  const active = count === n;
  return {
    padding: '4px 12px', fontSize: 11, borderRadius: 4, cursor: 'pointer', minWidth: 36, textAlign: 'center',
    border: active ? '1px solid var(--accent)' : '1px solid var(--border)',
    background: active ? 'var(--accent-bg)' : 'transparent',
    color: active ? colors.accent : 'var(--text-muted)',
    fontWeight: active ? 600 : 400,
  };
}

// Prefer structured {expected, actual} from the 400 body; fall back to parsing the message.
function parseVerifyError(e: ApiError, count: number): VerifyOutcome {
  const body = e.body || {};
  const m = e.message.match(/called (\d+) times, got (\d+)/i) || e.message.match(/expected (\d+).*?(\d+)/i);
  const expected = typeof body.expected === 'number' ? body.expected : (m ? Number(m[1]) : count);
  const actual = typeof body.actual === 'number' ? body.actual : (m ? Number(m[2]) : undefined);
  return { ok: false, msg: e.message, expected, actual };
}

function matchLabel(result: VerifyOutcome): string {
  if (result.ok) return 'Match';
  if (result.actual !== undefined && result.expected !== undefined && result.actual > result.expected) return 'Exceeded';
  return 'Mismatch';
}

function ActualCalls({ calls, navigate }: Readonly<{ calls: CallRecord[]; navigate: (p: string) => void }>) {
  return (
    <div className="verify-actual-calls">
      {calls.slice(0, 20).map((c, i) => {
        const ok = isCallOk(c);
        return (
          <button type="button" key={i} onClick={() => c.stubId && navigate(`/stubs/${c.stubId}`)}
            className="verify-call-row" data-ok={ok} style={{ cursor: c.stubId ? 'pointer' : 'default' }}>
            <span style={{ color: 'var(--text-muted)', fontFamily: 'var(--mono)' }}>{callTime(c.timestamp)}</span>
            <span style={{ color: ok ? colors.success : colors.error, fontWeight: 600 }}>{ok ? 'OK' : `err ${c.code}`}</span>
            {c.stubId ? <code style={{ color: 'var(--accent-text)' }}>{c.stubId.slice(0, 8)}</code> : <span style={{ color: 'var(--text-muted)' }}>no match</span>}
          </button>
        );
      })}
    </div>
  );
}

function VerifyResult({ result, service, method, actualCalls, navigate, onUseActual, onDismiss }: Readonly<{
  result: VerifyOutcome; service: string; method: string; actualCalls: CallRecord[];
  navigate: (p: string) => void; onUseActual: () => void; onDismiss: () => void;
}>) {
  return (
    <Card className="verify-result" style={{ borderColor: result.ok ? colors.success : colors.error, background: result.ok ? 'var(--success-bg)' : 'var(--error-bg)' }}>
      <div className="card-header verify-result-heading" style={{ color: result.ok ? colors.success : colors.error }}>
        {result.ok ? '✅ Passed' : '❌ Failed'}
      </div>
      <div className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 12 }}>
        <div style={{ display: 'flex', gap: 10, color: 'var(--text-secondary)' }}>
          <span>{service}/{method}</span>
        </div>
        <div className="verify-result-counts">
          <div className="verify-result-metric">
            <div style={{ fontSize: 11, color: 'var(--text-muted)', textTransform: 'uppercase' }}>Expected</div>
            <div style={{ fontSize: 22, fontWeight: 700, color: result.ok ? colors.success : 'var(--text)' }}>{result.expected}</div>
          </div>
          {result.actual !== undefined && (
            <div className="verify-result-metric">
              <div style={{ fontSize: 11, color: 'var(--text-muted)', textTransform: 'uppercase' }}>Actual</div>
              <div style={{ fontSize: 22, fontWeight: 700, color: result.ok ? colors.success : colors.error }}>{result.actual}</div>
            </div>
          )}
          <div className="verify-match-wrap">
            <div className="verify-match-label" data-ok={result.ok} style={{
              fontSize: 11, padding: '2px 8px', borderRadius: 4,
              background: result.ok ? 'var(--success-bg)' : 'var(--error-bg)',
              color: result.ok ? colors.success : colors.error, fontWeight: 600,
            }}>
              {matchLabel(result)}
            </div>
          </div>
        </div>
        {result.msg !== 'Verification passed' && (
          <div style={{ fontSize: 11, color: 'var(--text-muted)', marginTop: 2 }}>{result.msg}</div>
        )}
        {!result.ok && result.actual !== undefined && (
          <div className="verify-result-actions">
            <Button onClick={onUseActual}>
              <RotateCcw size={11} /> Use actual ({result.actual})
            </Button>
            <Button variant="ghost" onClick={onDismiss}>Dismiss</Button>
          </div>
        )}

        {/* Evidence: the actual calls behind the counter */}
        <div className="verify-evidence">
          <div className="verify-evidence-heading">
            <span className="section-title">Actual calls ({actualCalls.length})</span>
            <div className="verify-evidence-spacer" />
            {actualCalls.length > 0 && (
              <button className="btn btn-ghost btn-sm" onClick={() => navigate(`/history?q=${encodeURIComponent(method)}`)}>
                <ExternalLink size={11} /> History
              </button>
            )}
          </div>
          {actualCalls.length === 0
            ? <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>No matching calls recorded in this scope.</div>
            : <ActualCalls calls={actualCalls} navigate={navigate} />}
        </div>
      </div>
    </Card>
  );
}

export function VerifyPage() {
  const navigate = useNavigate();
  const session = useStore((s) => s.session);
  const verify = useVerify();
  const { data: dash } = useDashboard();
  const [params] = useSearchParams();
  const [service, setService] = useState(params.get('service') || '');
  const [method, setMethod] = useState(params.get('method') || '');
  const [count, setCount] = useState(1);
  const [result, setResult] = useState<VerifyOutcome | null>(null);

  const { data: scoped } = useScopedHistory(service, method, !!service && !!method);
  const actualCalls = useMemo(() => {
    if (!result || !scoped) return [];
    return [...scoped].sort(byTimestampDesc);
  }, [result, scoped]);

  const handleVerify = async () => {
    setResult(null);
    try {
      await verify.mutateAsync({ service, method, expectedCount: count });
      setResult({ ok: true, msg: 'Verification passed', expected: count, actual: count });
    } catch (err) {
      setResult(parseVerifyError(err as ApiError, count));
    }
  };

  return (
    <div className="page-enter verify-page">
      <header className="verify-heading">
        <h1>Verify Calls</h1>
        <p className="page-description">
          Verify that a specific endpoint received the expected number of calls.
        </p>
      </header>

      <div className="verify-scope-note">
        {session
          ? <>Counting this session's calls plus global ones — the same scope its stubs match in.</>
          : <>Counting every call, including those made under a session. Activate a session to narrow it.</>}
      </div>

      {dash && !dash.historyEnabled && (
        <div className="verify-history-warning" style={{ padding: '8px 12px', borderRadius: 'var(--radius)', border: '1px solid color-mix(in srgb, var(--warning) 25%, var(--border))', background: 'var(--warning-bg)', color: colors.warning, fontSize: 12.5 }}>
          <AlertTriangle size={14} /> Verify needs call history, which is disabled. Every check will report 0 actual calls. Enable with <code>HISTORY_ENABLED=true</code>.
        </div>
      )}

      <Card className="verify-form">
        <div className="card-header">Endpoint & Count</div>
        <div className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
          <MethodSelect service={service} method={method} onServiceChange={(s) => { setService(s); setMethod(''); setResult(null); }} onMethodChange={(m) => { setMethod(m); setResult(null); }} />

          <div>
            <label className="section-title" htmlFor="verify-count" style={{ display: 'block', marginBottom: 4 }}>Expected calls</label>
            <div className="verify-count-row">
              <input id="verify-count" type="number" min={0} value={count} onChange={(e) => setCount(Number(e.target.value))} className="input verify-count-input" />
              <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>calls</span>
              <div className="verify-presets">
                {PRESETS.map((n) => (
                  <button key={n} onClick={() => setCount(n)} style={presetBtn(n, count)}>{n}</button>
                ))}
              </div>
              {service && method && scoped && (
                <span className="verify-recorded">
                  recorded now: <strong style={{ color: 'var(--text-secondary)' }}>{scoped.length}</strong>
                </span>
              )}
            </div>
          </div>

          <div className="verify-active-scope">
            {session ? <Fingerprint size={12} color={colors.accent} /> : <Globe size={12} color={colors.success} />}
            <span style={{ fontSize: 11, color: 'var(--text-secondary)' }}>
              Session: <strong style={{ color: session ? colors.accent : colors.success }}>{session ? session.slice(0, 16) : 'Global (no session)'}</strong>
            </span>
            <div className="verify-scope-spacer" />
            <Button className="verify-submit" variant="primary" onClick={handleVerify} disabled={!service || !method || verify.isPending}>
              {verify.isPending ? 'Verifying...' : 'Verify'}
            </Button>
          </div>
        </div>
      </Card>

      {result && (
        <VerifyResult result={result} service={service} method={method} actualCalls={actualCalls} navigate={navigate}
          onUseActual={() => { setCount(result.actual!); setResult(null); }} onDismiss={() => setResult(null)} />
      )}
    </div>
  );
}
