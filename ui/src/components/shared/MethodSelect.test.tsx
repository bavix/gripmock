// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MethodSelect } from './MethodSelect';
import { useServices, useServiceMethods } from '../../hooks/useServices';

vi.mock('../../hooks/useServices', () => ({
  useServices: vi.fn(),
  useServiceMethods: vi.fn(),
}));

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

describe('MethodSelect', () => {
  it('shows a loading state while services are loading', async () => {
    vi.mocked(useServices).mockReturnValue({
      data: undefined,
      error: null,
      isLoading: true,
    } as ReturnType<typeof useServices>);
    vi.mocked(useServiceMethods).mockReturnValue({
      data: undefined,
      isFetching: false,
    } as ReturnType<typeof useServiceMethods>);

    render(<MethodSelect service="" method="" onServiceChange={vi.fn()} onMethodChange={vi.fn()} />);
    await userEvent.click(screen.getByRole('combobox', { name: 'Service and method' }));

    expect(screen.getByText('Loading...')).toBeInTheDocument();
  });

  it('shows a service loading error instead of a permanent spinner', async () => {
    vi.mocked(useServices).mockReturnValue({
      data: undefined,
      error: new Error('Services unavailable'),
      isLoading: false,
    } as ReturnType<typeof useServices>);
    vi.mocked(useServiceMethods).mockReturnValue({
      data: undefined,
      isFetching: false,
    } as ReturnType<typeof useServiceMethods>);

    render(<MethodSelect service="" method="" onServiceChange={vi.fn()} onMethodChange={vi.fn()} />);
    await userEvent.click(screen.getByRole('combobox', { name: 'Service and method' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Services unavailable');
    expect(screen.queryByText('Loading...')).not.toBeInTheDocument();
  });
});
