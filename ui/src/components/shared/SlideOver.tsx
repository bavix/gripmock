import { type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';
import { useFocusTrap } from '../../hooks/useFocusTrap';

interface SlideOverProps {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
  width?: string;
}

export function SlideOver({ open, onClose, title, children, width = '640px' }: Readonly<SlideOverProps>) {
  const ref = useFocusTrap<HTMLDivElement>(open, onClose);

  return createPortal((
    <div style={{
      position: 'fixed', inset: 0, zIndex: 150,
      pointerEvents: open ? 'auto' : 'none',
    }}>
      {open && (
        <button
          type="button"
          aria-label="Close"
          onClick={onClose}
          style={{ position: 'absolute', inset: 0, border: 'none', padding: 0, cursor: 'default', background: 'rgba(0,0,0,0.3)' }}
        />
      )}

      <div ref={ref} role="dialog" aria-modal={open} aria-hidden={!open} inert={!open} aria-label={title} tabIndex={-1} style={{
        position: 'absolute', top: 44, right: 0, bottom: 24,
        width: width, maxWidth: '100vw',
        background: 'var(--bg-elevated)',
        borderLeft: '1px solid var(--border)',
        boxShadow: 'var(--shadow-lg)',
        display: 'flex', flexDirection: 'column',
        transform: open ? 'translateX(0)' : 'translateX(100%)',
        transition: 'transform 0.2s ease',
      }}>
        <div style={{
          display: 'flex', alignItems: 'center', gap: 8,
          padding: '10px 14px', borderBottom: '1px solid var(--border)',
          flexShrink: 0, background: 'var(--bg-secondary)',
        }}>
          <span style={{ fontSize: 13, fontWeight: 600, flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{title}</span>
          <button type="button" onClick={onClose} className="btn btn-ghost btn-sm" aria-label="Close"><X size={15} /></button>
        </div>

        <div style={{ flex: 1, overflow: 'auto', padding: 14 }}>
          {children}
        </div>
      </div>
    </div>
  ), document.body);
}
