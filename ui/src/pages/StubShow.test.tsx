// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import type { Stub } from '../lib/types';
import { StubShow } from './StubShow';

const state = vi.hoisted(() => ({
  stub: undefined as unknown,
  allStubs: undefined as unknown,
  isLoading: false,
  error: null as unknown,
}));

vi.mock('../hooks/useStubs', () => ({
  useStub: () => ({ data: state.stub, isLoading: state.isLoading, error: state.error }),
  useStubs: () => ({ data: state.allStubs }),
}));
vi.mock('../hooks/useServices', () => ({ useServices: () => ({ data: [] }) }));
vi.mock('../hooks/useHistory', () => ({ useScopedHistory: () => ({ data: [] }) }));
vi.mock('../lib/api', () => ({ api: { post: vi.fn().mockResolvedValue(undefined) } }));

afterEach(cleanup);
beforeEach(() => {
  state.stub = undefined;
  state.allStubs = undefined;
  state.isLoading = false;
  state.error = null;
});

const stub = {
  id: 'stub-123', service: 'example.Service', method: 'Get', priority: 1,
  input: { equals: { name: 'demo' } }, output: { data: { ok: true } }, source: 'rest',
} satisfies Stub;

function CurrentPath() {
  return <span data-testid="current-path">{useLocation().pathname}</span>;
}

function renderDetail() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/stubs/stub-123']}>
        <Routes>
          <Route path="/stubs/:id" element={<StubShow />} />
          <Route path="/stubs/:id/edit" element={<div>Edit destination</div>} />
          <Route path="/stubs/test" element={<div>Test destination</div>} />
        </Routes>
        <CurrentPath />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('StubShow', () => {
  it('announces loading and not-found states', () => {
    state.isLoading = true;
    const { rerender } = renderDetail();
    expect(screen.getByRole('status')).toHaveTextContent('Loading');

    state.isLoading = false;
    state.error = new Error('Missing');
    rerender(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={['/stubs/stub-123']}>
          <Routes><Route path="/stubs/:id" element={<StubShow />} /></Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );
    expect(screen.getByRole('alert')).toHaveTextContent('Stub not found');
  });

  it('shows request, response, usage metadata, and detail actions', () => {
    state.stub = stub;
    state.allStubs = [stub, { ...stub, id: 'stub-higher', priority: 3 }];
    renderDetail();

    expect(screen.getByRole('heading', { name: 'example.Service/Get' })).toBeVisible();
    expect(screen.getByText('Request')).toBeVisible();
    expect(screen.getByText('Response')).toBeVisible();
    expect(screen.getByText('Possibly shadowed — 1 higher-priority stub on this method')).toBeVisible();
    expect(screen.getByText('Never matched')).toBeVisible();
    for (const action of ['Edit', 'Clone', 'YAML', 'Test', 'Inspect', 'Delete']) {
      expect(screen.getByRole('button', { name: action })).toBeVisible();
    }
  });

  it('opens the existing edit route from the detail action', async () => {
    state.stub = stub;
    renderDetail();

    await userEvent.click(screen.getByRole('button', { name: 'Edit' }));

    expect(screen.getByText('Edit destination')).toBeVisible();
  });

  it('keeps edit and delete unavailable for file stubs', () => {
    state.stub = { ...stub, source: 'file' } satisfies Stub;
    renderDetail();

    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Clone' })).toBeVisible();
  });
});
