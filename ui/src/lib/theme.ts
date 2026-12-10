import type { CSSProperties } from 'react';

export const colors = {
  accent: 'var(--accent-text)',
  success: 'var(--success)',
  error: 'var(--error)',
  warning: 'var(--warning)',
} as const;

// Mirrors the .btn CSS class so `style={btn(...)}` call-sites match `className="btn"`.
export function btn(variant: 'primary' | 'ghost' | 'default' = 'default', size: 'sm' | 'md' = 'md'): CSSProperties {
  const pad = size === 'sm' ? { padding: '3px 8px' } : { padding: '5px 9px' };
  const fs = size === 'sm' ? 11.5 : 13;
  const base: CSSProperties = {
    display: 'inline-flex', alignItems: 'center', justifyContent: 'center', gap: size === 'sm' ? 4 : 6,
    minHeight: size === 'sm' ? 28 : 32, fontWeight: 550, fontSize: fs, borderRadius: 'var(--radius)', cursor: 'pointer',
    transition: 'background 0.12s, border-color 0.12s, color 0.12s', userSelect: 'none', whiteSpace: 'nowrap',
    outline: 'none', textDecoration: 'none', lineHeight: 1.25,
    border: '1px solid var(--border-strong)',
    ...pad,
  };
  if (variant === 'primary') return { ...base, background: 'var(--accent)', color: '#fff', borderColor: 'var(--accent)', boxShadow: 'var(--shadow-sm)' };
  if (variant === 'ghost') return { ...base, background: 'transparent', color: 'var(--text-secondary)', borderColor: 'transparent' };
  return { ...base, background: 'var(--bg-elevated)', color: 'var(--text)' };
}
