// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { InspectPage } from './InspectPage';
import type { InspectCandidate, InspectReport } from '../lib/types';

const { inspectMutation } = vi.hoisted(() => ({
  inspectMutation: {
    mutateAsync: vi.fn(),
    isPending: false,
    isError: false,
    error: null,
  },
}));

vi.mock('../hooks/useInspect', () => ({ useInspect: () => inspectMutation }));
vi.mock('../hooks/useStubs', () => ({ useStub: () => ({ data: undefined }) }));
vi.mock('../lib/store', () => ({ useStore: (select: (state: { session: string }) => unknown) => select({ session: '' }) }));
vi.mock('../components/shared/MethodSelect', () => ({
  MethodSelect: ({ service, method, onServiceChange, onMethodChange }: {
    service: string; method: string; onServiceChange: (value: string) => void; onMethodChange: (value: string) => void;
  }) => (
    <>
      <label>Service<input aria-label="Service" value={service} onChange={(event) => onServiceChange(event.target.value)} /></label>
      <label>Method<input aria-label="Method" value={method} onChange={(event) => onMethodChange(event.target.value)} /></label>
    </>
  ),
}));
vi.mock('../components/json/MonacoEditor', () => ({
  MonacoEditor: ({ value, onChange, label }: { value: string; onChange: (value: string) => void; label: string }) => (
    <textarea aria-label={label} value={value} onChange={(event) => onChange(event.target.value)} />
  ),
}));

afterEach(cleanup);
beforeEach(() => {
  inspectMutation.mutateAsync.mockReset();
});

function candidate(id: string, method: string, fields: Partial<InspectCandidate> = {}): InspectCandidate {
  return {
    id,
    service: 'billing.v1.InvoiceService',
    method,
    priority: 0,
    times: 0,
    used: 0,
    visibleBySession: true,
    withinTimes: true,
    headersMatched: true,
    inputMatched: true,
    matched: false,
    specificity: 1,
    score: 1,
    ...fields,
  };
}

function report(candidates: InspectCandidate[], matchedStubId?: string): InspectReport {
  return {
    service: 'billing.v1.InvoiceService',
    method: 'GetInvoice',
    matchedStubId,
    fallbackToMethod: false,
    stages: [],
    candidates,
  };
}

function renderPage() {
  return render(<MemoryRouter><InspectPage /></MemoryRouter>);
}

describe('InspectPage', () => {
  it('shows the result, lets the user filter and diagnose candidates, and keeps target ID diagnostic-only', async () => {
    const winner = candidate('stub-winner', 'GetInvoice', { matched: true });
    const excluded = candidate('stub-excluded', 'GetInvoice', { excludedBy: ['input'] });
    inspectMutation.mutateAsync.mockResolvedValue(report([winner, excluded], winner.id));
    renderPage();

    fireEvent.change(screen.getByRole('textbox', { name: 'Service' }), { target: { value: 'billing.v1.InvoiceService' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Method' }), { target: { value: 'GetInvoice' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Target stub ID' }), { target: { value: excluded.id } });
    fireEvent.click(screen.getByRole('button', { name: 'Inspect' }));

    const result = await screen.findByRole('region', { name: 'Matching result' });
    expect(within(result).getByText('Matched')).toBeVisible();
    expect(inspectMutation.mutateAsync).toHaveBeenCalledWith(expect.not.objectContaining({ id: excluded.id }));

    fireEvent.click(screen.getByRole('button', { name: /stub-exc/ }));
    expect(within(screen.getByRole('region', { name: 'Candidate diagnosis' })).getByText(/Excluded at/)).toBeVisible();

    fireEvent.click(screen.getByRole('button', { name: 'excluded' }));
    expect(screen.getByRole('button', { name: /stub-exc/ })).toBeVisible();
    expect(screen.queryByRole('button', { name: /stub-win/ })).not.toBeInTheDocument();
  });

  it('shows no-match state and prevents inspection when either JSON editor is invalid', async () => {
    inspectMutation.mutateAsync.mockResolvedValue(report([]));
    renderPage();

    fireEvent.change(screen.getByRole('textbox', { name: 'Service' }), { target: { value: 'billing.v1.InvoiceService' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Method' }), { target: { value: 'GetInvoice' } });
    fireEvent.click(screen.getByRole('button', { name: 'Inspect' }));

    expect(within(await screen.findByRole('region', { name: 'Matching result' })).getByText('No stub matched')).toBeVisible();

    fireEvent.change(screen.getByRole('textbox', { name: 'Request payload' }), { target: { value: '{' } });
    expect(screen.getByRole('button', { name: 'Inspect' })).toBeDisabled();
  });
});
