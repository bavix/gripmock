// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import type { CallRecord } from '../lib/types';
import { HistoryList } from './HistoryList';

const state = vi.hoisted(() => ({
  session: null as string | null,
  data: null as null | { pages: Array<{ data: CallRecord[]; total: number }> },
  isLoading: false,
  error: null as Error | null,
  hasNextPage: false,
  isFetchingNextPage: false,
  fetchNextPage: vi.fn(),
  historyArgs: [] as unknown[][],
  errorCount: 0,
  purge: vi.fn(),
  purgePending: false,
  copyText: vi.fn(),
}));

vi.mock('../hooks/useHistory', () => ({
  useInfiniteHistory: (...args: unknown[]) => {
    state.historyArgs.push(args);
    return {
      data: state.data, isLoading: state.isLoading, error: state.error,
      hasNextPage: state.hasNextPage, isFetchingNextPage: state.isFetchingNextPage,
      fetchNextPage: state.fetchNextPage,
    };
  },
  useHistoryErrorCount: () => ({ data: state.errorCount }),
  usePurgeHistory: () => ({ mutate: state.purge, isPending: state.purgePending }),
}));
vi.mock('../lib/store', () => ({ useStore: (selector: (store: { session: string | null }) => unknown) => selector({ session: state.session }) }));
vi.mock('../hooks/useDashboard', () => ({ useDashboard: () => ({ data: { grpcAddr: 'localhost:4770' } }) }));
vi.mock('../lib/clipboard', () => ({ copyText: state.copyText, COPY_FAILED: 'Copy failed' }));
vi.mock('../components/shared/Toast', () => ({ useToast: () => ({ show: vi.fn() }) }));

const callOk: CallRecord = {
  service: 'shop.v1.Shop', method: 'GetItem', stubId: 'stub-abc',
  timestamp: '2026-11-15T12:00:00.000Z', requests: [{ id: 7 }], responses: [{ item: 'widget' }],
  session: 'session-a', code: 0, elapsedMs: 6,
};
const callError: CallRecord = {
  service: 'shop.v1.Shop', method: 'DeleteItem',
  timestamp: '2026-11-15T11:00:00.000Z', requests: [{ id: 8 }], responses: [],
  error: 'item not found', code: 5,
};

afterEach(cleanup);
beforeEach(() => {
  state.session = null;
  state.data = { pages: [{ data: [callOk, callError], total: 2 }] };
  state.isLoading = false;
  state.error = null;
  state.hasNextPage = false;
  state.isFetchingNextPage = false;
  state.fetchNextPage.mockReset();
  state.historyArgs = [];
  state.errorCount = 1;
  state.purge.mockReset();
  state.purgePending = false;
  state.copyText.mockReset().mockResolvedValue(true);
});

function CurrentLocation() {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}{location.search}</div>;
}

function renderHistory() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/history']}>
        <Routes>
          <Route path="/history" element={<><HistoryList /><CurrentLocation /></>} />
          <Route path="/inspect" element={<><div>Inspect</div><CurrentLocation /></>} />
          <Route path="/stubs/:id" element={<><div>Stub detail</div><CurrentLocation /></>} />
          <Route path="/stubs/create" element={<><div>Create stub</div><CurrentLocation /></>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

async function expandCall(service: string, method: string) {
  const row = screen.getByText(method).closest('tr');
  if (!row) throw new Error(`call row not found: ${service}/${method}`);
  await userEvent.click(row);
}

describe('HistoryList', () => {
  it('explains the history view and its active scope', () => {
    renderHistory();

    expect(screen.getByText('Review recorded calls, inspect payloads, and replay useful requests.')).toBeVisible();
  });

  it('selects the error-only feed and filters the displayed rows', async () => {
    renderHistory();
    await userEvent.click(screen.getByRole('button', { name: /Errors/ }));

    expect(state.historyArgs.at(-1)?.[2]).toBe(true);
    expect(screen.getByText('DeleteItem')).toBeVisible();
    expect(screen.queryByText('GetItem')).not.toBeInTheDocument();
  });

  it('shows only successful calls in the OK tab', async () => {
    renderHistory();
    await userEvent.click(screen.getByRole('button', { name: 'OK' }));

    expect(screen.getByText('GetItem')).toBeVisible();
    expect(screen.queryByText('DeleteItem')).not.toBeInTheDocument();
    expect(state.historyArgs.at(-1)?.[2]).toBe(false);
  });

  it('splits session calls from global calls in the active session scope', async () => {
    state.session = 'session-a';
    renderHistory();
    await userEvent.click(screen.getByRole('button', { name: /Mine/ }));

    expect(screen.getByText('GetItem')).toBeVisible();
    expect(screen.queryByText('DeleteItem')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /Global/ }));
    expect(screen.getByText('DeleteItem')).toBeVisible();
    expect(screen.queryByText('GetItem')).not.toBeInTheDocument();
  });

  it('loads older calls when another page is available', async () => {
    state.hasNextPage = true;
    state.data = { pages: [{ data: [callOk, callError], total: 100 }] };
    renderHistory();
    await userEvent.click(screen.getByRole('button', { name: 'Load older calls (98 more)' }));

    expect(state.fetchNextPage).toHaveBeenCalledOnce();
  });

  it('shows empty and error states', () => {
    state.data = { pages: [{ data: [], total: 0 }] };
    renderHistory();
    expect(screen.getByText('No calls recorded yet')).toBeVisible();
  });

  it('shows a history query error', () => {
    state.data = null;
    state.error = new Error('History unavailable');
    renderHistory();

    expect(screen.getByRole('alert')).toHaveTextContent('History unavailable');
  });

  it.each([
    [null, 'Delete recorded calls for the whole server?'],
    ['session-a', 'Delete recorded calls for session session-a?'],
  ])('asks before clearing calls in the current scope', async (session, message) => {
    state.session = session;
    const confirm = vi.fn().mockReturnValue(false);
    vi.stubGlobal('confirm', confirm);
    renderHistory();

    await userEvent.click(screen.getByRole('button', { name: 'Clear' }));

    expect(confirm).toHaveBeenCalledWith(message);
    expect(state.purge).not.toHaveBeenCalled();
  });

  it('opens the linked stub from the call row', async () => {
    renderHistory();
    await userEvent.click(screen.getByRole('button', { name: 'stub-abc' }));

    expect(screen.getByText('Stub detail')).toBeVisible();
    expect(screen.getByTestId('location')).toHaveTextContent('/stubs/stub-abc');
  });

  it('opens the call in Inspect with its request payload', async () => {
    renderHistory();
    await expandCall(callOk.service, callOk.method);
    await userEvent.click(screen.getByRole('button', { name: 'Inspect this call' }));

    expect(screen.getByText('Inspect')).toBeVisible();
    expect(screen.getByTestId('location').textContent).toContain('/inspect?');
    expect(screen.getByTestId('location').textContent).toContain('GetItem');
  });

  it('creates a stub from the expanded call', async () => {
    renderHistory();
    await expandCall(callOk.service, callOk.method);
    await userEvent.click(screen.getByRole('button', { name: 'Create stub from call' }));

    expect(screen.getByText('Create stub')).toBeVisible();
    expect(screen.getByTestId('location')).toHaveTextContent('/stubs/create?clone=1');
  });

  it('copies grpcurl from the call row', async () => {
    renderHistory();
    const row = screen.getByText(callOk.method).closest('tr');
    if (!row) throw new Error('call row not found');
    await userEvent.click(within(row).getByTitle('Copy grpcurl'));

    expect(state.copyText).toHaveBeenCalledOnce();
    expect(state.copyText.mock.calls[0][0]).toContain('grpcurl');
  });
});
