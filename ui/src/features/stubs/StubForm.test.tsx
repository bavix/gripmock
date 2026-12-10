// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { StubForm } from './StubForm';

const mocks = vi.hoisted(() => ({
  create: vi.fn(),
  update: vi.fn(),
}));

vi.mock('../../hooks/useStubs', () => ({
  useCreateStub: () => ({ mutateAsync: mocks.create }),
  useUpdateStub: () => ({ mutateAsync: mocks.update }),
  useStubs: () => ({ data: [] }),
}));

vi.mock('../../hooks/useServices', () => ({
  useServiceMethod: () => ({ data: undefined }),
}));

vi.mock('../../components/shared/MethodSelect', () => ({
  MethodSelect: ({ service, method }: { service: string; method: string }) => <div>{service}/{method}</div>,
}));

vi.mock('../../components/json/MonacoEditor', () => ({
  MonacoEditor: ({ value, onChange }: { value: string; onChange: (value: string) => void }) => <textarea aria-label="JSON editor" value={value} onChange={(event) => onChange(event.target.value)} />,
}));

vi.mock('../../lib/api', () => ({ api: { post: vi.fn().mockResolvedValue([]) } }));
vi.mock('../../lib/store', () => ({ useStore: (selector: (state: { session: string; theme: string }) => unknown) => selector({ session: '', theme: 'light' }) }));

afterEach(cleanup);
beforeEach(() => {
  mocks.create.mockReset().mockResolvedValue([]);
  mocks.update.mockReset().mockResolvedValue([]);
});

function renderForm(initial?: Record<string, unknown>) {
  return render(<MemoryRouter><StubForm initial={initial} /></MemoryRouter>);
}

describe('StubForm', () => {
  it('labels the shared form according to create or edit mode', () => {
    const { rerender } = renderForm();
    expect(screen.getByRole('heading', { name: 'Create Stub' })).toBeVisible();

    rerender(<MemoryRouter><StubForm initial={{ id: 'stub-123' }} /></MemoryRouter>);
    expect(screen.getByRole('heading', { name: 'Edit Stub' })).toBeVisible();
  });

  it('submits the standard create payload through the create mutation', async () => {
    renderForm({ service: 'example.Service', method: 'Get' });

    await userEvent.click(screen.getByRole('button', { name: 'Save' }));

    expect(mocks.create).toHaveBeenCalledWith({
      service: 'example.Service', method: 'Get', priority: 0, options: { times: 0 },
      input: { equals: {} }, output: { data: {} },
    });
  });

  it('submits the existing id through the update mutation', async () => {
    renderForm({ id: 'stub-123', service: 'example.Service', method: 'Get' });

    await userEvent.click(screen.getByRole('button', { name: 'Save' }));

    expect(mocks.update).toHaveBeenCalledWith({
      id: 'stub-123', service: 'example.Service', method: 'Get', priority: 0, options: { times: 0 },
      input: { equals: {} }, output: { data: {} },
    });
  });

  it('announces a save failure to assistive technology', async () => {
    mocks.create.mockRejectedValue(new Error('Unable to save stub'));
    renderForm({ service: 'example.Service', method: 'Get' });

    await userEvent.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Unable to save stub');
  });

  it('announces invalid JSON and prevents saving until it is fixed', () => {
    renderForm({ service: 'example.Service', method: 'Get' });

    fireEvent.change(screen.getAllByRole('textbox', { name: 'JSON editor' })[0], { target: { value: '{bad' } });

    expect(screen.getByRole('alert')).toHaveTextContent('Invalid JSON in: input equals');
    expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  it('keeps optional editor sections available on demand', async () => {
    renderForm({ service: 'example.Service', method: 'Get' });

    await userEvent.click(screen.getByRole('button', { name: 'Headers Matcher' }));

    expect(screen.getByRole('group', { name: 'Header matcher mode' })).toBeVisible();
  });
});
