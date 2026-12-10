import { expect, it } from 'vitest';
import { colors } from './theme';
// @ts-expect-error Node built-in types are not included in the browser app's tsconfig.
import { readFileSync } from 'node:fs';

const css = readFileSync(new URL('../index.css', import.meta.url), 'utf8');
const callsTrend = readFileSync(new URL('../features/dashboard/CallsTrend.tsx', import.meta.url), 'utf8');
const coverageDonut = readFileSync(new URL('../features/dashboard/CoverageDonut.tsx', import.meta.url), 'utf8');

function tokensFor(block: string) {
  return Object.fromEntries([...block.matchAll(/--([\w-]+):\s*(#[\da-fA-F]{3,6})/g)].map(([, name, value]) => [name, value]));
}

function luminance(hex: string) {
  const digits = hex.slice(1);
  const rgb = digits.length === 3
    ? [...digits].map((digit) => parseInt(digit + digit, 16))
    : [0, 2, 4].map((offset) => parseInt(digits.slice(offset, offset + 2), 16));
  const [r, g, b] = rgb.map((value) => {
    const channel = value / 255;
    return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(foreground: string, background: string) {
  const values = [luminance(foreground), luminance(background)].sort((a, b) => b - a);
  return (values[0] + 0.05) / (values[1] + 0.05);
}

it('keeps semantic text colors readable on primary and secondary surfaces in both themes', () => {
  expect(css).toContain('--bg-primary');
  const blocks = [...css.matchAll(/:root(?:\[data-theme="dark"\])?\s*\{([^}]*)\}/g)];

  expect(blocks).toHaveLength(2);
  for (const [, block] of blocks) {
    const tokens = tokensFor(block);
    for (const foreground of ['text-muted', 'accent-text', 'success', 'error', 'warning']) {
      for (const background of ['bg-primary', 'bg-secondary']) {
        expect(contrast(tokens[foreground], tokens[background]), `${foreground} on ${background}`).toBeGreaterThanOrEqual(4.5);
      }
    }
  }
});

it('uses theme-aware semantic tokens for inline status colors', () => {
  expect(colors).toEqual({
    accent: 'var(--accent-text)',
    success: 'var(--success)',
    error: 'var(--error)',
    warning: 'var(--warning)',
  });
});

it('uses shared semantic tokens for dashboard chart colors', () => {
  expect(callsTrend).toContain('var(--accent-text)');
  expect(callsTrend).toContain('var(--error)');
  expect(callsTrend).not.toMatch(/#[\da-f]{3,8}/i);
  expect(coverageDonut).toContain('var(--success)');
  expect(coverageDonut).toContain('var(--warning)');
  expect(coverageDonut).not.toMatch(/#[\da-f]{3,8}/i);
});
