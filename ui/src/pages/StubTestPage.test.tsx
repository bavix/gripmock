// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { api } from '../lib/api';
import { StubTestPage } from './StubTestPage';

vi.mock('../lib/api', () => ({ api: { post: vi.fn() } }));
vi.mock('../hooks/useServices', () => ({ useServiceMethod: () => ({ data: undefined }) }));
vi.mock('../components/shared/MethodSelect', () => ({
  MethodSelect: ({ service, method }: { service: string; method: string }) => <div>{service}/{method}</div>,
}));
vi.mock('../components/json/MonacoEditor', () => ({
  MonacoEditor: ({ value, onChange }: { value: string; onChange: (value: string) => void }) => (
    <textarea aria-label="JSON editor" value={value} onChange={(event) => onChange(event.target.value)} />
  ),
}));

afterEach(cleanup);
beforeEach(() => { vi.mocked(api.post).mockReset(); });

function CurrentLocation() {
  const location = useLocation();
  return <span data-testid="location">{location.pathname}{location.search}</span>;
}

function renderPage(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/stubs/test${search}`]}>
      <Routes>
        <Route path="/stubs/test" element={<StubTestPage />} />
        <Route path="/stubs/:id" element={<div>Stub detail</div>} />
        <Route path="/inspect" element={<div>Inspect page</div>} />
        <Route path="/stubs/create" element={<div>Create stub</div>} />
      </Routes>
      <CurrentLocation />
    </MemoryRouter>,
  );
}

describe('StubTestPage', () => {
  it('seeds the service, method, stub ID, payload, and headers from the query', () => {
    renderPage('?service=example.Service&method=Get&id=stub-1&payload=%7B%22name%22%3A%22Ada%22%7D&headers=%7B%22x-test%22%3A%22yes%22%7D');

    expect(screen.getByText('example.Service/Get')).toBeVisible();
    expect(screen.getByPlaceholderText('Filter by stub UUID')).toHaveValue('stub-1');
    expect(screen.getAllByLabelText('JSON editor')[0]).toHaveValue('{"name":"Ada"}');
    expect(screen.getAllByLabelText('JSON editor')[1]).toHaveValue('{"x-test":"yes"}');
  });

  it('shows a successful match and links to the matching stub', async () => {
    vi.mocked(api.post).mockResolvedValue({ id: 'stub-1', data: { ok: true } });
    renderPage('?service=example.Service&method=Get&id=stub-1&payload=%7B%22name%22%3A%22Ada%22%7D&headers=%7B%22x-test%22%3A%22yes%22%7D');

    await userEvent.click(screen.getByRole('button', { name: /Search/ }));

    expect(api.post).toHaveBeenCalledWith('/stubs/search', {
      service: 'example.Service', method: 'Get', id: 'stub-1', data: { name: 'Ada' }, headers: { 'x-test': 'yes' },
    });
    expect(await screen.findByText('Match found')).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'View stub →' }));
    expect(screen.getByText('Stub detail')).toBeVisible();
  });

  it('shows no-match diagnostics and follow-up actions', async () => {
    vi.mocked(api.post).mockRejectedValue(new Error('Closest match: stub-2'));
    renderPage('?service=example.Service&method=Get');

    await userEvent.click(screen.getByRole('button', { name: /Search/ }));

    expect(await screen.findByText('No match')).toBeVisible();
    expect(screen.getByText('Closest match: stub-2')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Create stub from this request' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Inspect ranking' })).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'Inspect ranking' }));
    expect(screen.getByText('Inspect page')).toBeVisible();
  });

  it('opens the create-stub flow from a no-match result', async () => {
    vi.mocked(api.post).mockRejectedValue(new Error('No match'));
    renderPage('?service=example.Service&method=Get');

    await userEvent.click(screen.getByRole('button', { name: /Search/ }));
    await userEvent.click(await screen.findByRole('button', { name: 'Create stub from this request' }));

    expect(screen.getByText('Create stub')).toBeVisible();
  });

  it('blocks search and identifies invalid request payload JSON', async () => {
    renderPage('?service=example.Service&method=Get');
    fireEvent.change(screen.getAllByLabelText('JSON editor')[0], { target: { value: '{bad' } });

    expect(screen.getByRole('alert')).toHaveTextContent('Request payload is not valid JSON');
    const search = screen.getByRole('button', { name: /Search/ });
    expect(search).toBeDisabled();
    await userEvent.click(search);
    expect(api.post).not.toHaveBeenCalled();
  });

  it('blocks search and identifies invalid optional headers JSON', async () => {
    renderPage('?service=example.Service&method=Get');
    fireEvent.change(screen.getAllByLabelText('JSON editor')[1], { target: { value: '{bad' } });

    expect(screen.getByRole('alert')).toHaveTextContent('Request headers are not valid JSON');
    const search = screen.getByRole('button', { name: /Search/ });
    expect(search).toBeDisabled();
    await userEvent.click(search);
    expect(api.post).not.toHaveBeenCalled();
  });
});
