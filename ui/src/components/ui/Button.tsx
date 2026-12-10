import type { ReactNode, CSSProperties } from 'react';

interface BtnProps {
  children: ReactNode;
  onClick?: () => void;
  variant?: 'primary' | 'ghost' | 'default';
  size?: 'sm' | 'md';
  disabled?: boolean;
  style?: CSSProperties;
  className?: string;
}

export function Button({ children, onClick, variant = 'default', size = 'sm', disabled, style, className }: Readonly<BtnProps>) {
  const cls = ['btn', size === 'sm' ? 'btn-sm' : '', variant !== 'default' ? `btn-${variant}` : '', className].filter(Boolean).join(' ');
  return (
    <button type="button" className={cls} onClick={onClick} disabled={disabled} style={style}>
      {children}
    </button>
  );
}
