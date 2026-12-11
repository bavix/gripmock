// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router-dom';
import { SessionPage } from './SessionPage';

const state = vi.hoisted(() => ({
  session: 'active-session',
  recent: ['local-session', 'shared-session'],
  backendSessions: ['server-session', 'shared-session'],
  stubs: [
    { id: 'one', service: 'shop.v1.Shop', method: 'Get', priority: 0, input: {}, output: {}, session: 'local-session' },
    { id: 'two', service: 'shop.v1.Shop', method: 'Get', priority: 0, input: {}, output: {}, session: 'local-session' },
  ],
  setSession: vi.fn(),
  trackSession: vi.fn(),
  purge: vi.fn(),
  toast: vi.fn(),
  copyText: vi.fn(),
  newSessionId: vi.fn(),
}));

vi.mock('../lib/store', () => ({
  useStore: (selector: (store: { session: string | null; recentSessions: string[]; setSession: typeof state.setSession; trackSession: typeof state.trackSession }) => unknown) =>
    selector({ session: state.session, recentSessions: state.recent, setSession: state.setSession, trackSession: state.trackSession }),
}));
vi.mock('../hooks/useSessions', () => ({
  useSessions: () => ({ data: { sessions: state.backendSessions } }),
  usePurgeSession: () => ({ mutate: state.purge, isPending: false }),
}));
vi.mock('../hooks/useStubs', () => ({ useStubs: () => ({ data: state.stubs }) }));
vi.mock('../components/shared/Toast', () => ({ useToast: () => ({ show: state.toast }) }));
vi.mock('../lib/clipboard', () => ({ copyText: state.copyText, COPY_FAILED: 'Copy failed' }));
vi.mock('../lib/ids', () => ({ newSessionId: state.newSessionId }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
beforeEach(() => {
  state.session = 'active-session';
  state.recent = ['local-session', 'shared-session'];
  state.backendSessions = ['server-session', 'shared-session'];
  state.setSession.mockReset();
  state.trackSession.mockReset();
  state.purge.mockReset();
  state.toast.mockReset();
  state.copyText.mockReset().mockResolvedValue(true);
  state.newSessionId.mockReset().mockReturnValue('sess-new001');
});

function renderSessionPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter><SessionPage /></MemoryRouter>
    </QueryClientProvider>,
  );
}

async function purgeKnownSession(id: string) {
  const sessionButton = screen.getByRole('button', { name: id });
  const sessionPill = sessionButton.parentElement;
  if (!sessionPill) throw new Error(`session pill not found: ${id}`);
  await userEvent.click(within(sessionPill).getByTitle("Delete this session's stubs and calls"));
}

describe('SessionPage', () => {
  it('explains how the active scope affects requests and listings', () => {
    renderSessionPage();

    expect(screen.getByText('Switch request scope and manage recent or server-seen sessions.')).toBeVisible();
  });

  it('activates and tracks a known session', async () => {
    renderSessionPage();
    await userEvent.click(screen.getByRole('button', { name: 'local-session' }));

    expect(state.setSession).toHaveBeenCalledWith('local-session');
    expect(state.trackSession).toHaveBeenCalledWith('local-session');
  });

  it('shows active, recent, and server sessions once each', () => {
    renderSessionPage();

    expect(screen.getByRole('button', { name: 'active-session' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'local-session' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'server-session' })).toBeVisible();
    expect(screen.getAllByRole('button', { name: 'shared-session' })).toHaveLength(1);
    expect(screen.getByTitle('session-scoped stubs')).toHaveTextContent('2');
  });

  it('creates a session ID and switches to it', async () => {
    renderSessionPage();
    await userEvent.click(screen.getByRole('button', { name: 'New session' }));

    expect(state.setSession).toHaveBeenCalledWith('sess-new001');
    expect(state.trackSession).toHaveBeenCalledWith('sess-new001');
    expect(state.toast).toHaveBeenCalledWith('Switched to sess-new001');
  });

  it('does not purge a session when confirmation is canceled', async () => {
    const confirm = vi.fn().mockReturnValue(false);
    vi.stubGlobal('confirm', confirm);
    renderSessionPage();
    await purgeKnownSession('local-session');

    expect(confirm).toHaveBeenCalledWith('Delete every stub and recorded call of session local-session?');
    expect(state.purge).not.toHaveBeenCalled();
  });

  it('purges the selected session after confirmation', async () => {
    vi.stubGlobal('confirm', vi.fn().mockReturnValue(true));
    renderSessionPage();
    await purgeKnownSession('local-session');

    expect(state.purge).toHaveBeenCalledWith('local-session', expect.objectContaining({ onSuccess: expect.any(Function), onError: expect.any(Function) }));
  });

  it('copies the active session ID', async () => {
    renderSessionPage();
    await userEvent.click(screen.getByRole('button', { name: 'Copy active session ID' }));

    expect(state.copyText).toHaveBeenCalledWith('active-session');
  });
});
