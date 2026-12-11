// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { VerifyPage } from './VerifyPage';

const state = vi.hoisted(() => ({
  session: null as string | null,
  calls: [] as unknown[],
  dash: { historyEnabled: true },
  mutateAsync: vi.fn(),
}));

vi.mock('../hooks/useVerify', () => ({ useVerify: () => ({ mutateAsync: state.mutateAsync, isPending: false }) }));
vi.mock('../hooks/useHistory', () => ({ useScopedHistory: () => ({ data: state.calls }) }));
vi.mock('../hooks/useDashboard', () => ({ useDashboard: () => ({ data: state.dash }) }));
vi.mock('../lib/store', () => ({ useStore: (selector: (store: { session: string | null }) => unknown) => selector({ session: state.session }) }));
vi.mock('../components/shared/MethodSelect', () => ({
  MethodSelect: ({ service, method }: { service: string; method: string }) => <div>{service}/{method}</div>,
}));

afterEach(cleanup);
beforeEach(() => {
  state.session = null;
  state.calls = [];
  state.dash = { historyEnabled: true };
  state.mutateAsync.mockReset();
});

function renderVerify() {
  return render(
    <MemoryRouter initialEntries={['/verify?service=example.Service&method=Get']}>
      <VerifyPage />
    </MemoryRouter>,
  );
}

describe('VerifyPage', () => {
  it('shows a passed result and the empty scoped-history explanation', async () => {
    state.mutateAsync.mockResolvedValue(undefined);
    renderVerify();

    await userEvent.click(screen.getByRole('button', { name: 'Verify' }));

    expect(state.mutateAsync).toHaveBeenCalledWith({ service: 'example.Service', method: 'Get', expectedCount: 1 });
    expect(screen.getByText('✅ Passed')).toBeVisible();
    expect(screen.getByText('No matching calls recorded in this scope.')).toBeVisible();
  });

  it('shows the structured mismatch evidence and lets the user use the actual count', async () => {
    state.mutateAsync.mockRejectedValue(Object.assign(new Error('Count differs'), { body: { expected: 3, actual: 1 } }));
    renderVerify();

    await userEvent.click(screen.getByRole('button', { name: 'Verify' }));

    expect(screen.getByText('❌ Failed')).toBeVisible();
    expect(screen.getByText('Mismatch')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Use actual (1)' })).toBeVisible();
    await userEvent.click(screen.getByRole('button', { name: 'Use actual (1)' }));
    expect(screen.getByRole('spinbutton')).toHaveValue(1);
    expect(screen.queryByText('❌ Failed')).not.toBeInTheDocument();
  });

  it('explains global verification scope when no session is active', () => {
    renderVerify();

    expect(screen.getByText(/Counting every call, including those made under a session/)).toBeVisible();
    expect(screen.getByText('Global (no session)')).toBeVisible();
  });

  it('explains session-plus-global verification scope when a session is active', () => {
    state.session = 'session-alpha';
    renderVerify();

    expect(screen.getByText(/Counting this session's calls plus global ones/)).toBeVisible();
    expect(screen.getByText('Session:')).toBeVisible();
    expect(screen.getByText('session-alpha')).toBeVisible();
  });
});
