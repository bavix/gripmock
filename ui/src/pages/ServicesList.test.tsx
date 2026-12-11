// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import type { Service, Stub } from '../lib/types';
import { ServicesList } from './ServicesList';

const state = vi.hoisted(() => ({
  services: [] as Service[],
  stubs: [] as Stub[],
}));

vi.mock('../hooks/useServices', () => ({
  useServices: () => ({ data: state.services, isLoading: false }),
  useServiceMethod: () => ({ data: undefined, isFetching: false }),
}));
vi.mock('../hooks/useStubs', () => ({ useStubs: () => ({ data: state.stubs }) }));
vi.mock('../hooks/useDescriptors', () => ({ useDescriptors: () => ({ data: undefined }) }));
vi.mock('../components/shared/Toast', () => ({ useToast: () => ({ show: vi.fn() }) }));

afterEach(cleanup);
beforeEach(() => {
  state.services = [
    {
      id: 'catalog.v1.CatalogService', package: 'catalog.v1', name: 'CatalogService',
      methods: [
        { id: 'GetItem', name: 'GetItem', methodType: 'unary', requestType: 'GetItemRequest', responseType: 'GetItemResponse', clientStreaming: false, serverStreaming: false },
        { id: 'ListItems', name: 'ListItems', methodType: 'server_streaming', requestType: 'ListItemsRequest', responseType: 'ListItemsResponse', clientStreaming: false, serverStreaming: true },
      ],
    },
    {
      id: 'billing.v1.BillingService', package: 'billing.v1', name: 'BillingService',
      methods: [{ id: 'Charge', name: 'Charge', methodType: 'unary', requestType: 'ChargeRequest', responseType: 'ChargeResponse', clientStreaming: false, serverStreaming: false }],
    },
  ];
  state.stubs = [
    { id: 'stub-1', service: 'CatalogService', method: 'GetItem', priority: 0, input: {}, output: {} },
    { id: 'stub-2', service: 'catalog.v1.CatalogService', method: 'ListItems', priority: 0, input: {}, output: {} },
  ];
});

function CurrentLocation() {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}{location.search}</div>;
}

function renderServices(search = '') {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[`/services${search}`]}>
        <Routes>
          <Route path="/services" element={<><ServicesList /><CurrentLocation /></>} />
          <Route path="/stubs/create" element={<><div>Create stub</div><CurrentLocation /></>} />
          <Route path="/history" element={<><div>History</div><CurrentLocation /></>} />
          <Route path="/stubs" element={<><div>Stubs</div><CurrentLocation /></>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

async function expandCatalogService() {
  const serviceCell = screen.getByText('catalog.v1.CatalogService');
  const row = serviceCell.closest('tr');
  if (!row) throw new Error('service row not found');
  await userEvent.click(row);
}

describe('ServicesList', () => {
  it('explains the service catalog and its coverage at the top of the page', () => {
    renderServices();

    expect(screen.getByText('Browse RPCs, check stub coverage, and open method history.')).toBeVisible();
  });

  it('filters services by method name', async () => {
    renderServices();
    await userEvent.type(screen.getByRole('textbox', { name: 'Search services and methods' }), 'listitems');

    expect(screen.getByText('CatalogService')).toBeVisible();
    expect(screen.queryByText('BillingService')).not.toBeInTheDocument();
  });

  it('shows coverage calculated from fully-qualified and bare service references', () => {
    renderServices();

    expect(screen.getByText('2/2 covered')).toBeVisible();
    expect(screen.getByText('0/1 covered')).toBeVisible();
  });

  it.each([
    ['Create a stub for this method', '/stubs/create?service=catalog.v1.CatalogService&method=GetItem'],
    ['View calls to this method', '/history?q=GetItem'],
    ['Stubs', '/stubs?service=catalog.v1.CatalogService&method=GetItem'],
  ])('navigates from a method to its %s destination', async (action, destination) => {
    renderServices();
    await expandCatalogService();

    const methodRow = screen.getByText('GetItem').closest('.card-header');
    expect(methodRow).not.toBeNull();
    await userEvent.click(within(methodRow as HTMLElement).getByRole('button', { name: action }));

    expect(screen.getByTestId('location')).toHaveTextContent(destination);
  });
});
