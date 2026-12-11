// @vitest-environment jsdom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { TopBar } from './TopBar';
import { StatusBar } from './StatusBar';

const session = 'session-with-a-very-long-identifier-012345678901234567890123456789';

vi.mock('../../lib/store', () => ({
  useStore: (selector: (state: Record<string, unknown>) => unknown) => selector({
    theme: 'dark', setTheme: vi.fn(), session, setSession: vi.fn(), trackSession: vi.fn(), recentSessions: [],
  }),
}));
vi.mock('../../hooks/useReadiness', () => ({ useReadiness: () => ({ ready: false, offline: true, label: 'offline' }) }));
vi.mock('../../hooks/useSessions', () => ({ useSessions: () => ({ data: undefined }) }));
vi.mock('../../hooks/useFocusTrap', () => ({ useFocusTrap: () => ({ current: null }) }));

afterEach(cleanup);

describe('mobile shell controls', () => {
  it('keeps the full session scope available while exposing responsive styling hooks', () => {
    render(<><TopBar onToggleSidebar={vi.fn()} sidebarOpen={false} /><StatusBar /></>);

    const trigger = screen.getByRole('button', { name: session });
    expect(trigger).toHaveClass('session-scope-trigger');
    expect(screen.getByText(session, { selector: '.session-scope-label' })).toBeInTheDocument();
    expect(screen.getByText(`scope: ${session}`)).toHaveClass('statusbar-scope');
  });
});
