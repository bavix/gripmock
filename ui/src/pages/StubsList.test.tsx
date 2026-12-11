// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router-dom';
import { StubsList } from './StubsList';
import type { Stub } from '../lib/types';

const stub: Stub = {
  id: 'stub-12345678',
  service: 'billing.v1.InvoiceService',
  method: 'GetInvoice',
  priority: 10,
  input: { equals: { invoiceId: 'INV-42' } },
  output: { data: { status: 'paid' } },
  source: 'rest',
};

const queryState = vi.hoisted(() => ({ rows: [] as unknown[], total: 1, isLoading: false }));

vi.mock('../hooks/useServices', () => ({ useServices: () => ({ data: [] }) }));
vi.mock('../hooks/useStubs', () => ({
  useCreateStub: () => ({ mutateAsync: vi.fn() }),
  useInfiniteStubs: () => ({ data: { pages: [{ data: queryState.rows, total: queryState.total }] }, hasNextPage: false, isLoading: queryState.isLoading, isFetchingNextPage: false, fetchNextPage: vi.fn() }),
  useStubsPage: () => ({ data: { data: queryState.rows, total: queryState.total }, isLoading: queryState.isLoading }),
}));
vi.mock('../hooks/useSearch', () => ({
  useSmartSearch: () => ({ search: vi.fn() }),
  isUuid: () => false,
}));
vi.mock('../hooks/useCopy', () => ({ useCopy: () => ({ copied: false, copy: vi.fn() }) }));
vi.mock('../components/shared/Toast', () => ({ useToast: () => ({ show: vi.fn() }) }));

afterEach(cleanup);
beforeEach(() => {
  queryState.rows = [stub];
  queryState.total = 1;
  queryState.isLoading = false;
});

function renderStubs() {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter><StubsList /></MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('StubsList', () => {
  it('defaults to the compact list and keeps the table switch', () => {
    renderStubs();

    expect(screen.getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Table' })).toHaveAttribute('aria-pressed', 'false');
    expect(screen.getByText('billing.v1.InvoiceService/GetInvoice')).toBeVisible();
  });

  it('provides a named search and togglable matcher filters', () => {
    renderStubs();

    expect(screen.getByRole('searchbox', { name: 'Search stubs' })).toBeVisible();
    expect(screen.getByRole('group', { name: 'Filter by matcher' })).toBeVisible();
    const equals = within(screen.getByRole('group', { name: 'Filter by matcher' })).getByRole('button', { name: 'equals' });
    expect(equals).toHaveClass('matcher-filter-chip');
    expect(equals).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(equals);
    expect(equals).toHaveAttribute('aria-pressed', 'true');
  });

  it('expands a stub row without losing its actions', () => {
    renderStubs();
    fireEvent.click(screen.getByRole('button', { name: /billing\.v1\.InvoiceService\/GetInvoice/ }));

    expect(screen.getByRole('button', { name: 'View' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Clone' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Test' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'View' })).toHaveClass('btn', 'btn-sm');
  });

  it('shows a loading state before the first list page arrives', () => {
    queryState.isLoading = true;
    renderStubs();

    expect(screen.getByRole('status')).toHaveTextContent('Loading stubs');
  });

  it('distinguishes no stubs from filtered empty results and lets filters be cleared', () => {
    queryState.rows = [];
    queryState.total = 0;
    renderStubs();

    expect(screen.getByText('No stubs found')).toBeVisible();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search stubs' }), { target: { value: 'missing' } });

    expect(screen.getByText('No stubs match these filters')).toBeVisible();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('No stubs found')).toBeVisible();
  });
});
