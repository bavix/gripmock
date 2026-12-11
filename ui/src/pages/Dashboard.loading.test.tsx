// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { Dashboard } from './Dashboard';

vi.mock('../hooks/useDashboard', () => ({
  useDashboard: () => ({ data: undefined, isLoading: true, error: null, refetch: vi.fn() }),
}));
vi.mock('../hooks/useHistory', () => ({ useRecentHistory: () => ({ data: undefined }) }));

afterEach(cleanup);

describe('Dashboard loading state', () => {
  it('exposes the loading skeleton as a named busy status', () => {
    render(<MemoryRouter><Dashboard /></MemoryRouter>);

    expect(screen.getByRole('status', { name: 'Loading dashboard' })).toHaveAttribute('aria-busy', 'true');
  });
});
