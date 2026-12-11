// @vitest-environment jsdom
import { render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { Button } from './Button';

it('uses shared size classes for compact and regular buttons', () => {
  const { rerender } = render(<Button size="sm">Compact</Button>);
  expect(screen.getByRole('button', { name: 'Compact' }).className).toContain('btn-sm');

  rerender(<Button size="md">Regular</Button>);
  expect(screen.getByRole('button', { name: 'Regular' }).className).not.toContain('btn-sm');
});
