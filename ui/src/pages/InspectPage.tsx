import { useState, useEffect, useRef, useMemo } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useInspect } from '../hooks/useInspect';
import { useStub } from '../hooks/useStubs';
import { useStore } from '../lib/store';
import { MethodSelect } from '../components/shared/MethodSelect';
import { MonacoEditor } from '../components/json/MonacoEditor';
import { Button } from '../components/ui/Button';
import { Card } from '../components/ui/Card';
import { Bug, ChevronRight, CheckCircle2, XCircle, MinusCircle, Eye, Search, RotateCcw, Fingerprint, Crosshair, Trophy, AlertCircle } from 'lucide-react';
import { colors } from '../lib/theme';
import { requestMessages, responseMessages, prettyJson, hasContent, evalMatcherFields, outputTemplate, type FieldRule } from '../lib/stub';
import type { InspectReport, InspectCandidate, InspectStage, Stub } from '../lib/types';
import { chainSummary, explainOutcome, stageLabel, STAGE_LABEL } from './inspectChain';

function jsonErr(s: string): string | null {
  const t = (s ?? '').trim();
  if (!t) return null;
  try { JSON.parse(t); return null; } catch (e) { return (e as Error).message; }
}

function parseObject(text: string): unknown {
  try { return JSON.parse(text || '{}'); } catch { return {}; }
}

function mismatches(input: Record<string, unknown>, matcher?: Parameters<typeof evalMatcherFields>[1]): FieldRule[] | null {
  const rows = evalMatcherFields(input, matcher).filter((r) => !r.ok);
  return rows.length ? rows : null;
}

const REASON_TEXT: Record<string, string> = {
  id: 'stub ID did not match',
  service: 'different service',
  method: 'different method',
  session: 'not visible in this session',
  times: 'call limit exhausted',
  headers: 'header matcher did not match',
  input: 'input matcher did not match',
  id_lookup: 'skipped — pinned by stub ID',
  not_selected: 'another stub was selected',
};
const reasonText = (r: string) => REASON_TEXT[r] ?? r;

// Selection order: matched wins; otherwise higher priority, then specificity, then score.
function rankValue(c: InspectCandidate): number[] {
  return [c.matched ? 1 : 0, (c.excludedBy?.length ?? 0) === 0 ? 1 : 0, c.priority, c.specificity, c.score];
}
function byRank(a: InspectCandidate, b: InspectCandidate): number {
  const ra = rankValue(a), rb = rankValue(b);
  for (let i = 0; i < ra.length; i++) if (rb[i] !== ra[i]) return rb[i] - ra[i];
  return 0;
}

export function InspectPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const session = useStore((s) => s.session);
  const inspect = useInspect();
  const [service, setService] = useState(params.get('service') || '');
  const [method, setMethod] = useState(params.get('method') || '');
  const [target, setTarget] = useState(params.get('id') || '');
  const [payload, setPayload] = useState(params.get('payload') || '{\n  "name": "John",\n  "age": 30\n}');
  const [headers, setHeaders] = useState(params.get('headers') || '{\n  "authorization": "Bearer eyJ..."\n}');
  const [result, setResult] = useState<InspectReport | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [showAll, setShowAll] = useState(false);
  const [candFilter, setCandFilter] = useState<'all' | 'qualified' | 'excluded'>('all');
  const autoRan = useRef(false);
  const payloadErr = useMemo(() => jsonErr(payload), [payload]);
  const headersErr = useMemo(() => jsonErr(headers), [headers]);

  const handleInspect = async () => {
    setResult(null); setSelectedId(null); setShowAll(false);
    let p: Record<string, unknown>[] | undefined;
    let h: Record<string, string> | undefined;
    try { const x = JSON.parse(payload); p = Array.isArray(x) ? x : [x]; } catch {}
    try { h = JSON.parse(headers); } catch {}

    // NOTE: we intentionally do NOT send the target id — we want the full
    // candidate set (all stubs on the method) so we can explain ranking.
    const body: Record<string, unknown> = { service, method, headers: h, input: p };
    if (session) body.session = session;

    try {
      const res = await inspect.mutateAsync(body as any);
      setResult(res);
      const tgt = target && res.candidates?.find((c) => c.id === target || c.id.startsWith(target));
      setSelectedId(tgt ? tgt.id : (res.matchedStubId ?? null));
    } catch (err) {
      setResult({ service, method, error: (err as Error).message, candidates: [], stages: [] });
    }
  };

  useEffect(() => {
    if (autoRan.current) return;
    // Only auto-run when the seeded payload/headers are valid JSON — otherwise
    // we'd silently inspect with dropped input and show a misleading "no match".
    if (params.get('service') && params.get('method') && !payloadErr && !headersErr) {
      autoRan.current = true;
      handleInspect();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const ranked = useMemo(() => [...(result?.candidates ?? [])].sort(byRank), [result]);
  const winner = useMemo(() => ranked.find((c) => c.matched) ?? null, [ranked]);
  const shown = useMemo(() => ranked.filter((c) => {
    if (candFilter === 'qualified') return (c.excludedBy?.length ?? 0) === 0;
    if (candFilter === 'excluded') return (c.excludedBy?.length ?? 0) > 0;
    return true;
  }), [ranked, candFilter]);
  const visible = showAll ? shown : shown.slice(0, 15);
  const selected = ranked.find((c) => c.id === selectedId) ?? null;
  const targetId = target ? (ranked.find((c) => c.id === target || c.id.startsWith(target))?.id ?? null) : null;
  // Fetch the selected stub by id directly — the candidate list can be large
  // and server-paginated, so we can't rely on a preloaded full-stub set.
  const { data: selectedStub } = useStub(selected?.id ?? '');

  return (
    <div className="page-enter inspect-page">
      <header className="inspect-heading">
        <div>
          <h1><Bug size={19} aria-hidden="true" /> Inspect matching</h1>
          <p className="page-description">Run a request through the matcher and see which stub wins, or why it does not.</p>
        </div>
        {session && <span className="inspect-session"><Fingerprint size={13} /> Session <code>{session.slice(0, 10)}</code></span>}
      </header>

      <section className="inspect-request card" aria-label="Request">
        <div className="inspect-request-heading">
          <div>
            <h2>Request</h2>
            <p>Choose an endpoint, then provide the payload and headers to match.</p>
          </div>
          {session && <span className="inspect-session"><Fingerprint size={13} /> Scoped to <code>{session.slice(0, 10)}</code></span>}
        </div>
        <div className="inspect-request-body">
          <MethodSelect service={service} method={method} onServiceChange={(s) => { setService(s); setMethod(''); }} onMethodChange={setMethod} />
          <label className="inspect-target">
            <span><Crosshair size={14} aria-hidden="true" /> Target stub <small>optional</small></span>
            <input value={target} onChange={(e) => setTarget(e.target.value)}
              placeholder="Paste a stub ID to highlight its diagnosis"
              aria-label="Target stub ID" className="input inspect-target-input" />
          </label>
          <div className="inspect-editors">
            <div className="inspect-editor-field" role="group" aria-label="Request payload">
              <span>Request payload</span>
              <MonacoEditor value={payload} onChange={setPayload} height={104} label="Request payload" />
              {payloadErr && <div style={jsonErrStyle}><AlertCircle size={11} /> {payloadErr}</div>}
            </div>
            <div className="inspect-editor-field" role="group" aria-label="Headers">
              <span>Headers</span>
              <MonacoEditor value={headers} onChange={setHeaders} height={104} label="Headers" />
              {headersErr && <div style={jsonErrStyle}><AlertCircle size={11} /> {headersErr}</div>}
            </div>
          </div>
          <div className="inspect-request-actions">
            <Button variant="primary" onClick={handleInspect} disabled={!service || !method || inspect.isPending || !!payloadErr || !!headersErr}>
              <Search size={14} /> {inspect.isPending ? 'Inspecting…' : 'Inspect'}
            </Button>
            <Button onClick={() => { setPayload('{\n  "name": "John",\n  "age": 30\n}'); setHeaders('{\n  "authorization": "Bearer eyJ..."\n}'); setResult(null); }}>
              <RotateCcw size={13} /> Reset example
            </Button>
            <Button onClick={() => { setPayload('{}'); setHeaders('{}'); setTarget(''); setResult(null); }}>Clear</Button>
          </div>
        </div>
      </section>

      {inspect.isError && (
        <div style={banner('error')}>{(inspect.error as Error).message}</div>
      )}

      {result && (
        <section className="inspect-result" aria-label="Matching result" role="region">
          {result.error && <div style={banner('warning')}>{result.error}</div>}

          <ResultHeader result={result} explanation={explainOutcome(result, ranked)} />
          {result.stages && result.stages.length > 0 && <MatchChain stages={result.stages} />}

          <div className="inspect-workspace">
            <section className="inspect-candidates" aria-label="Candidates">
              <div className="inspect-candidates-heading">
                <h2>Candidates <span>{shown.length}{shown.length !== ranked.length ? ` / ${ranked.length}` : ''}</span></h2>
                {ranked.length > 1 && (
                  <div className="tabs" role="group" aria-label="Candidate filters">
                    {(['all', 'qualified', 'excluded'] as const).map((k) => (
                      <button type="button" key={k} className={`tab ${candFilter === k ? 'active' : ''}`} onClick={() => setCandFilter(k)} aria-pressed={candFilter === k}>{k}</button>
                    ))}
                  </div>
                )}
              </div>
              <div className="inspect-candidate-list">
                {shown.length === 0 && <div className="empty">No {candFilter !== 'all' ? candFilter : ''} candidates.</div>}
                {visible.map((c) => (
                  <CandidateRow key={c.id} rank={ranked.indexOf(c) + 1} candidate={c} selected={selectedId === c.id}
                    isTarget={c.id === targetId} onSelect={() => setSelectedId(c.id)} />
                ))}
              </div>
              {shown.length > 15 && (
                <Button className="btn-sm" onClick={() => setShowAll(!showAll)}>
                  {showAll ? 'Show less' : `Show all ${shown.length}`}
                </Button>
              )}
            </section>

            <section className="inspect-diagnosis" aria-label="Candidate diagnosis" aria-live="polite">
              {selected
                ? <Diagnosis candidate={selected} winner={winner} isTarget={selected.id === targetId} navigate={navigate} stub={selectedStub && selectedStub.id === selected.id ? selectedStub : undefined} payloadText={payload} headersText={headers} fallbackToMethod={result.fallbackToMethod} />
                : <div className="inspect-diagnosis-empty"><Crosshair size={18} /><p>Select a candidate to see why it matched, was excluded, or lost.</p></div>}
            </section>
          </div>
        </section>
      )}
    </div>
  );
}

const jsonErrStyle: React.CSSProperties = { display: 'flex', alignItems: 'center', gap: 4, marginTop: 3, fontSize: 11, color: colors.error };

function banner(status: 'error' | 'warning'): React.CSSProperties {
  return { padding: 10, borderRadius: 'var(--radius)', border: `1px solid color-mix(in srgb, var(--${status}) 25%, var(--border))`, background: `var(--${status}-bg)`, color: `var(--${status})`, fontSize: 12.5 };
}

function ResultHeader({ result, explanation }: Readonly<{ result: InspectReport; explanation: string }>) {
  return (
    <div className="inspect-outcome" data-matched={Boolean(result.matchedStubId)}>
      {result.matchedStubId ? (
        <span className="inspect-outcome-status is-matched">
          <CheckCircle2 size={18} /> Matched <code>{result.matchedStubId.slice(0, 12)}</code>
        </span>
      ) : (
        <span className="inspect-outcome-status is-unmatched">
          <XCircle size={18} /> No stub matched
        </span>
      )}
      {result.similarStubId && (
        <span className="inspect-outcome-nearest">Nearest <code>{result.similarStubId.slice(0, 12)}</code></span>
      )}
      {result.fallbackToMethod && <span className="chip" style={{ background: 'var(--accent-bg)', color: 'var(--accent-text)' }}>method fallback</span>}
      <code className="inspect-outcome-endpoint">{result.service}/{result.method}</code>
      <p>{explanation}</p>
    </div>
  );
}

function MatchChain({ stages }: Readonly<{ stages: InspectStage[] }>) {
  const [open, setOpen] = useState(false);
  const summary = chainSummary(stages);

  return (
    <section className="inspect-chain" aria-label="Match chain">
      <button type="button" onClick={() => setOpen((v) => !v)} aria-expanded={open}
        className="inspect-chain-trigger">
        <ChevronRight size={14} className={open ? 'is-open' : ''} />
        <strong>Match chain</strong>
        <span className="inspect-chain-summary">{summary.text}</span>
        <span className="inspect-chain-count">{stages.length} step{stages.length === 1 ? '' : 's'}</span>
      </button>

      {open && (
        <div className="inspect-chain-stages">
          {stages.map((s, i) => {
            const delta = s.after - s.before;

            return (
              <div key={`${s.name}-${i}`} className="inspect-chain-stage" data-change={delta < 0 ? 'removed' : delta > 0 ? 'added' : 'same'}>
                <span>{stageLabel(s.name)}</span>
                <code>{s.before}→{s.after}</code>
                {delta !== 0 && (
                  <span className="inspect-chain-delta">
                    {delta > 0 ? '+' : '−'}{Math.abs(delta)}
                  </span>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

function CandidateRow({ rank, candidate, selected, isTarget, onSelect }: Readonly<{ rank: number; candidate: InspectCandidate; selected: boolean; isTarget: boolean; onSelect: () => void }>) {
  const excluded = (candidate.excludedBy?.length ?? 0) > 0;
  return (
    <button type="button" onClick={onSelect} className="inspect-candidate" data-candidate-id={candidate.id}
      data-selected={selected} data-target={isTarget} aria-pressed={selected}>
      <span className="inspect-candidate-rank">{rank}</span>
      <code className="inspect-candidate-id">{candidate.id.slice(0, 8)}</code>
      <span className="inspect-candidate-method">{candidate.service}/{candidate.method}</span>
      <span className="inspect-candidate-metric" title="priority">P{candidate.priority}</span>
      <span className="inspect-candidate-metric" title="specificity">S{candidate.specificity}</span>
      {candidate.matched
        ? <span className="inspect-candidate-state is-selected">selected</span>
        : excluded
        ? <span className="inspect-candidate-state is-excluded">excluded · {candidate.excludedBy!.join(', ')}</span>
        : <span className="inspect-candidate-state is-outranked">qualified</span>}
    </button>
  );
}

// Prefer the authoritative per-stage events (3 states: passed/failed/skipped);
// fall back to the boolean checks when events are absent.
type Check = { stage: string; label: string; state: 'passed' | 'failed' | 'skipped'; reason: string };

function computeHeaderDiff(candidate: InspectCandidate, stub: Stub | undefined, headersText: string): FieldRule[] | null {
  if (candidate.headersMatched || !stub || !hasContent(stub.headers)) return null;
  return mismatches(parseObject(headersText) as Record<string, unknown>, stub.headers as Record<string, unknown>);
}

// Streaming stubs keep the matcher in inputs[] (input is null) — diff msg #1.
function computeInputDiff(candidate: InspectCandidate, stub: Stub | undefined, payloadText: string): FieldRule[] | null {
  if (candidate.inputMatched || !stub) return null;
  const parsed = parseObject(payloadText);
  const payload = (Array.isArray(parsed) ? (parsed[0] ?? {}) : parsed) as Record<string, unknown>;
  const matcher = hasContent(stub.input) ? stub.input : requestMessages(stub)[0];
  return mismatches(payload, matcher);
}

function buildChecks(candidate: InspectCandidate, fallbackToMethod = false): Check[] {
  if (candidate.events && candidate.events.length > 0) {
    const checks: Check[] = candidate.events.map((e) => {
      // A stub reached by the method fallback fails the service check by design;
      // showing that as a red cross on the stub that served the response reads as
      // a contradiction.
      const viaFallback = fallbackToMethod && candidate.matched
        && e.stage === 'service_method' && e.result !== 'passed' && e.reason === 'service';

      return {
        stage: e.stage,
        label: STAGE_LABEL[e.stage] ?? e.stage,
        state: viaFallback ? 'skipped' : e.result === 'passed' ? 'passed' : e.result === 'skipped' ? 'skipped' : 'failed',
        reason: viaFallback
          ? 'matched by method (service fallback)'
          : e.reason && e.result !== 'passed' ? reasonText(e.reason) : '',
      } as Check;
    });

    const failedEarlier = checks.some((c) => c.stage !== 'selected' && c.state === 'failed');

    return checks.filter((c) => !(c.stage === 'selected' && c.state === 'failed' && failedEarlier));
  }

  return [
    { stage: 'session', label: 'Session scope', state: candidate.visibleBySession ? 'passed' : 'failed', reason: '' },
    { stage: 'times', label: 'Times limit', state: candidate.withinTimes ? 'passed' : 'failed', reason: '' },
    { stage: 'headers', label: 'Header matcher', state: candidate.headersMatched ? 'passed' : 'failed', reason: '' },
    { stage: 'input', label: 'Input matcher', state: candidate.inputMatched ? 'passed' : 'failed', reason: '' },
  ];
}

function computeVerdict(candidate: InspectCandidate, excluded: boolean): { color: string; text: string } {
  if (candidate.matched) return { color: colors.success, text: 'Selected — this stub served the response.' };
  if (excluded) return { color: colors.error, text: `Excluded at "${candidate.excludedBy!.join(', ')}" — did not qualify.` };
  return { color: colors.warning, text: 'Qualified, but another stub was selected.' };
}

function checkIcon(state: Check['state']) {
  if (state === 'passed') return <CheckCircle2 size={13} color={colors.success} style={{ flexShrink: 0, marginTop: 1 }} />;
  if (state === 'skipped') return <MinusCircle size={13} color={'var(--text-muted)'} style={{ flexShrink: 0, marginTop: 1 }} />;
  return <XCircle size={13} color={colors.error} style={{ flexShrink: 0, marginTop: 1 }} />;
}

function CriteriaList({ checks }: Readonly<{ checks: Check[] }>) {
  return (
    <div>
      <div className="section-title" style={{ marginBottom: 4 }}>Criteria</div>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
        {checks.map((c, i) => (
          <div key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: 6, fontSize: 12 }}>
            {checkIcon(c.state)}
            <span style={{ color: c.state === 'passed' ? 'var(--text)' : 'var(--text-muted)', minWidth: 120 }}>{c.label}</span>
            {c.reason && <span style={{ color: c.state === 'skipped' ? 'var(--text-muted)' : colors.error, fontSize: 11.5 }}>{c.reason}</span>}
          </div>
        ))}
      </div>
    </div>
  );
}

function OutrankedNote({ candidate, winner, outranked }: Readonly<{ candidate: InspectCandidate; winner: InspectCandidate | null; outranked: boolean }>) {
  if (!outranked || !winner || winner.id === candidate.id) return null;
  return (
    <div style={{ padding: 10, borderRadius: 'var(--radius)', background: 'var(--warning-bg)', border: '1px solid color-mix(in srgb, var(--warning) 25%, var(--border))' }}>
      <div style={{ fontWeight: 600, color: colors.warning, marginBottom: 4, display: 'flex', alignItems: 'center', gap: 5 }}>
        <Trophy size={13} /> Lost to {winner.id.slice(0, 8)}
      </div>
      <div style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{whyLost(candidate, winner)}</div>
      <div style={{ display: 'flex', gap: 16, marginTop: 6, fontSize: 11.5 }}>
        <Compare label="priority" a={candidate.priority} b={winner.priority} />
        <Compare label="specificity" a={candidate.specificity} b={winner.specificity} />
        <Compare label="score" a={+candidate.score.toFixed(3)} b={+winner.score.toFixed(3)} />
      </div>
    </div>
  );
}

function Diagnosis({ candidate, winner, isTarget, navigate, stub, payloadText, headersText, fallbackToMethod }: Readonly<{ candidate: InspectCandidate; winner: InspectCandidate | null; isTarget: boolean; navigate: (p: string) => void; stub?: Stub; payloadText: string; headersText: string; fallbackToMethod?: boolean }>) {
  const excluded = (candidate.excludedBy?.length ?? 0) > 0;
  const outranked = !candidate.matched && !excluded;
  const headerDiff = useMemo(() => computeHeaderDiff(candidate, stub, headersText), [candidate, stub, headersText]);
  const diff = useMemo(() => computeInputDiff(candidate, stub, payloadText), [candidate, stub, payloadText]);
  const checks = buildChecks(candidate, fallbackToMethod);
  const verdict = computeVerdict(candidate, excluded);

  return (
    <Card style={{ borderColor: candidate.matched ? colors.success : isTarget ? colors.warning : 'var(--border)' }}>
      <div className="card-header" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
        {isTarget && <Crosshair size={12} style={{ color: colors.warning }} />}
        Diagnosis
      </div>
      <div className="card-body" style={{ display: 'flex', flexDirection: 'column', gap: 10, fontSize: 12.5 }}>
        <div>
          <div style={{ fontWeight: 600 }}>{candidate.service}/{candidate.method}</div>
          <code style={{ fontSize: 11, color: 'var(--text-muted)' }}>{candidate.id}</code>
        </div>

        <div style={{ fontWeight: 600, color: verdict.color }}>{verdict.text}</div>

        <div style={{ display: 'flex', gap: 14, flexWrap: 'wrap', color: 'var(--text-muted)', fontSize: 11.5 }}>
          <span>priority <strong style={{ color: 'var(--text)' }}>{candidate.priority}</strong></span>
          <span>specificity <strong style={{ color: 'var(--text)' }}>{candidate.specificity}</strong></span>
          <span>score <strong style={{ color: 'var(--text)' }}>{candidate.score.toFixed(3)}</strong></span>
          <span>used <strong style={{ color: 'var(--text)' }}>{candidate.used}/{candidate.times || '∞'}</strong></span>
        </div>

        <CriteriaList checks={checks} />

        {headerDiff && <FieldMismatchList title="Header field mismatches" rows={headerDiff} />}
        {diff && <FieldMismatchList title="Input field mismatches" rows={diff} />}

        <StubDefinition stub={stub} candidate={candidate} />

        <OutrankedNote candidate={candidate} winner={winner} outranked={outranked} />

        <Button className="btn-sm" onClick={() => navigate(`/stubs/${candidate.id}`)} style={{ alignSelf: 'flex-start' }}>
          <Eye size={12} /> Open stub
        </Button>
      </div>
    </Card>
  );
}

function FieldMismatchList({ title, rows }: Readonly<{ title: string; rows: FieldRule[] }>) {
  return (
    <div>
      <div className="section-title" style={{ marginBottom: 4 }}>{title}</div>
      <div style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
        {rows.map((r) => (
          <div key={`${r.kind}:${r.field}`} style={{ display: 'flex', alignItems: 'baseline', gap: 6, fontSize: 11.5, fontFamily: 'var(--mono)', flexWrap: 'wrap' }}>
            <XCircle size={12} color={colors.error} style={{ alignSelf: 'center', flexShrink: 0 }} />
            <span style={{ color: 'var(--text)', minWidth: 90 }}>{r.field}</span>
            <span className="badge" style={{ background: 'var(--bg-tertiary)', color: 'var(--text-secondary)' }} title="matcher kind">{r.kind}</span>
            <code style={{ color: colors.success }}>{JSON.stringify(r.expected)}</code>
            <span style={{ color: 'var(--text-muted)' }}>got</span>
            <code style={{ color: colors.error }}>{r.actual === undefined ? '(absent)' : JSON.stringify(r.actual)}</code>
          </div>
        ))}
      </div>
    </div>
  );
}

function StubDefinition({ stub, candidate }: Readonly<{ stub?: Stub; candidate: InspectCandidate }>) {
  if (!stub) {
    return (
      <div>
        <div className="section-title" style={{ marginBottom: 4 }}>Stub definition</div>
        <div style={{ fontSize: 11.5, color: 'var(--text-muted)', fontStyle: 'italic' }}>
          Loading stub <code>{candidate.id.slice(0, 8)}</code>…
        </div>
      </div>
    );
  }

  const reqMsgs = requestMessages(stub);
  const resMsgs = responseMessages(stub);
  const reqStream = reqMsgs.length > 1;
  const resStream = (Array.isArray(stub.output?.stream) ? stub.output.stream.length : 0) > 0;
  const isErr = !!stub.output?.error || (stub.output?.code ?? 0) > 0;
  const headersJson = hasContent(stub.headers) ? prettyJson(stub.headers) : '';

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
      <div className="section-title">Stub definition</div>

      {headersJson && (
        <>
          <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>Headers matcher</div>
          <pre className="json-block">{headersJson}</pre>
        </>
      )}

      <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
        {reqStream ? `Request stream · ${reqMsgs.length} msgs` : 'Request matcher'}
      </div>
      {reqMsgs.length === 0
        ? <div style={{ fontSize: 11, color: 'var(--text-muted)', fontStyle: 'italic' }}>any request</div>
        : reqMsgs.map((m, i) => <pre key={i} className="json-block">{reqStream ? `# ${i + 1}\n` : ''}{prettyJson(m) || '{}'}</pre>)}

      <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
        {isErr ? 'Error response' : stub.output?.template ? 'Response template' : resStream ? `Response stream · ${resMsgs.length} msgs` : 'Response'}
      </div>
      {isErr
        ? <pre className="json-block" style={{ color: colors.error }}>{`code ${stub.output?.code ?? 0}${stub.output?.error ? '\n' + stub.output.error : ''}`}</pre>
        : outputTemplate(stub)
        ? <pre className="json-block">{outputTemplate(stub)}</pre>
        : resMsgs.length === 0
          ? <div style={{ fontSize: 11, color: 'var(--text-muted)', fontStyle: 'italic' }}>empty</div>
          : resMsgs.map((rm, i) => <pre key={i} className="json-block">{resStream ? `# ${i + 1}\n` : ''}{prettyJson(rm) || '{}'}</pre>)}
    </div>
  );
}

function whyLost(c: InspectCandidate, w: InspectCandidate): string {
  if (w.priority !== c.priority) return `Winner has higher priority (${w.priority} > ${c.priority}). Priority is compared first.`;
  if (w.specificity !== c.specificity) return `Equal priority, but winner is more specific (${w.specificity} > ${c.specificity} matched fields).`;
  if (w.score !== c.score) return `Equal priority and specificity, but winner scored higher (${w.score.toFixed(3)} > ${c.score.toFixed(3)}).`;
  return 'Tie-breaker resolved in the winner\'s favour (insertion order).';
}

function Compare({ label, a, b }: Readonly<{ label: string; a: number; b: number }>) {
  const win = b >= a;
  return (
    <span style={{ color: 'var(--text-muted)' }}>
      {label}: <strong style={{ color: a >= b ? colors.success : 'var(--text)' }}>{a}</strong>
      <span style={{ margin: '0 3px' }}>vs</span>
      <strong style={{ color: win ? colors.success : 'var(--text)' }}>{b}</strong>
    </span>
  );
}
