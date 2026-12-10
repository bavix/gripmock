// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { Dashboard } from './Dashboard';

vi.mock('../hooks/useDashboard', () => ({
  useDashboard: () => ({
    data: {
      appName: 'gripmock', version: 'dev', goVersion: 'go1.27.4', goos: 'darwin', goarch: 'arm64',
      numCPU: 8, startedAt: '2026-11-14T10:22:01Z', uptimeSeconds: 60, ready: true, historyEnabled: true,
      totalServices: 2, totalStubs: 3, usedStubs: 1, unusedStubs: 2, coveredMethods: 1, totalMethods: 2,
      grpcAddr: '127.0.0.1:5470', gatewayAddr: '127.0.0.1:5469', httpAddr: '127.0.0.1:5471',
      totalSessions: 0, runtimeDescriptors: 0, totalHistory: 0, historyErrors: 0,
    },
    isLoading: false,
    error: null,
    refetch: vi.fn(),
  }),
}));

vi.mock('../hooks/useHistory', () => ({
  useRecentHistory: () => ({ data: [] }),
}));

vi.mock('../features/dashboard/CallsTrend', () => ({ default: () => <div>Call trend</div> }));
vi.mock('../features/dashboard/CoverageDonut', () => ({ default: () => <div>Method coverage</div> }));

afterEach(cleanup);

function renderDashboard() {
  return render(<MemoryRouter><Dashboard /></MemoryRouter>);
}

describe('Dashboard', () => {
  it('shows operational summary before activity', () => {
    const { container } = renderDashboard();
    const status = screen.getByRole('region', { name: 'Server status' });
    const activity = screen.getByRole('region', { name: 'Call activity' });

    expect(within(status).getByText('Operational')).toBeVisible();
    expect(within(status).getByText('127.0.0.1:5470')).toBeVisible();
    expect(within(status).getByRole('button', { name: /New stub/ })).toBeVisible();
    expect(container.compareDocumentPosition(activity) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('shows an empty call-activity message when there is no history', () => {
    renderDashboard();

    expect(within(screen.getByRole('region', { name: 'Call activity' })).getByText(/No calls yet/)).toBeVisible();
  });
});
