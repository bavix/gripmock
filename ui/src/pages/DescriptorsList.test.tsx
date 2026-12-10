// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { api } from '../lib/api';
import { DescriptorsList } from './DescriptorsList';

const state = vi.hoisted(() => ({
  data: { serviceIDs: ['shop.v1.ShopService'] } as { serviceIDs: string[] } | undefined,
  isLoading: false,
  upload: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('../hooks/useDescriptors', () => ({
  useDescriptors: () => ({ data: state.data, isLoading: state.isLoading }),
  useUploadDescriptor: () => ({ mutateAsync: state.upload, isPending: false }),
}));
vi.mock('../lib/api', () => ({ api: { delete: vi.fn() } }));
vi.mock('../components/shared/Toast', () => ({ useToast: () => ({ show: state.toast }) }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
beforeEach(() => {
  state.data = { serviceIDs: ['shop.v1.ShopService'] };
  state.isLoading = false;
  state.upload.mockReset();
  state.toast.mockReset();
  vi.mocked(api.delete).mockReset();
});

function CurrentLocation() {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}{location.search}</div>;
}

function renderDescriptors() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={['/descriptors']}>
        <Routes>
          <Route path="/descriptors" element={<><DescriptorsList /><CurrentLocation /></>} />
          <Route path="/services" element={<><div>Services page</div><CurrentLocation /></>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('DescriptorsList', () => {
  it('shows a loading state while runtime descriptors are fetched', () => {
    state.data = undefined;
    state.isLoading = true;
    renderDescriptors();

    expect(screen.getByText('Loading…')).toBeVisible();
  });

  it('explains the empty runtime descriptor list', () => {
    state.data = { serviceIDs: [] };
    renderDescriptors();

    expect(screen.getByText(/No descriptors added at runtime/)).toBeVisible();
  });

  it('uploads a selected descriptor and shows the registered services', async () => {
    state.upload.mockResolvedValue({ serviceIDs: ['shop.v1.ShopService'] });
    renderDescriptors();
    const file = new File(['descriptor bytes'], 'shop.pb', { type: 'application/octet-stream' });

    await userEvent.upload(screen.getByLabelText('Descriptor file'), file);
    await userEvent.click(screen.getByRole('button', { name: 'Upload' }));

    expect(state.upload).toHaveBeenCalledWith(file);
    expect(await screen.findByText(/Registered 1 service/)).toBeVisible();
    expect(screen.getAllByText('shop.v1.ShopService')).toHaveLength(2);
  });

  it('shows upload failures without losing the page', async () => {
    state.upload.mockRejectedValue(new Error('Invalid descriptor set'));
    renderDescriptors();

    await userEvent.upload(screen.getByLabelText('Descriptor file'), new File(['bad'], 'bad.pb'));
    await userEvent.click(screen.getByRole('button', { name: 'Upload' }));

    expect(await screen.findByText('Invalid descriptor set')).toBeVisible();
  });

  it('opens the service in Services', async () => {
    renderDescriptors();
    await userEvent.click(screen.getByTitle('View in Services'));

    expect(screen.getByText('Services page')).toBeVisible();
    expect(screen.getByTestId('location')).toHaveTextContent('/services?q=shop.v1.ShopService');
  });

  it('does not delete a service when unregister confirmation is canceled', async () => {
    const confirm = vi.fn().mockReturnValue(false);
    vi.stubGlobal('confirm', confirm);
    renderDescriptors();

    await userEvent.click(screen.getByTitle('Unregister this service'));

    expect(confirm).toHaveBeenCalledWith('Unregister shop.v1.ShopService?');
    expect(api.delete).not.toHaveBeenCalled();
  });

  it('deletes a service after confirmation and keeps existing feedback', async () => {
    vi.stubGlobal('confirm', vi.fn().mockReturnValue(true));
    vi.mocked(api.delete).mockResolvedValue(undefined);
    renderDescriptors();

    await userEvent.click(screen.getByTitle('Unregister this service'));

    expect(api.delete).toHaveBeenCalledWith('/services/shop.v1.ShopService');
    expect(state.toast).toHaveBeenCalledWith('Unregistered shop.v1.ShopService');
  });
});
