import { useState, type KeyboardEvent, type ReactNode } from 'react';
import { TopBar } from './TopBar';
import { Sidebar } from './Sidebar';
import { StatusBar } from './StatusBar';

export function AppShell({ children }: Readonly<{ children: ReactNode }>) {
  const [collapsed, setCollapsed] = useState(true);
  const closeOnMobile = () => {
    if (window.matchMedia('(max-width: 767px)').matches) {
      setCollapsed(true);
      document.getElementById('main-content')?.focus();
    }
  };
  const closeWithEscape = (event: KeyboardEvent) => {
    if (event.key === 'Escape' && window.matchMedia('(max-width: 767px)').matches) {
      setCollapsed(true);
      document.getElementById('sidebar-toggle')?.focus();
    }
  };

  return (
    <div className="app-shell" style={{ height: '100%', display: 'flex', flexDirection: 'column' }} onKeyDown={closeWithEscape}>
      <a href="#main-content" className="skip-link">Skip to content</a>
      <TopBar onToggleSidebar={() => setCollapsed((v) => !v)} sidebarOpen={!collapsed} />
      <div style={{ flex: 1, display: 'flex', overflow: 'hidden' }}>
        <button className="sidebar-backdrop" type="button" aria-label="Close navigation" aria-hidden={collapsed} tabIndex={collapsed ? -1 : 0} onClick={() => { setCollapsed(true); document.getElementById('sidebar-toggle')?.focus(); }} />
        <aside id="app-sidebar" className="app-sidebar" data-open={!collapsed} style={{
          width: collapsed ? 48 : 200,
          flexShrink: 0,
          background: 'var(--bg-secondary)',
          borderRight: '1px solid var(--border)',
          overflow: 'hidden',
          transition: 'width 0.15s ease',
        }}>
          <Sidebar collapsed={collapsed} onNavigate={closeOnMobile} />
        </aside>
        <main id="main-content" className="app-main" tabIndex={-1} style={{ flex: 1, overflow: 'auto', background: 'var(--bg-primary)' }}>
          <div className="app-main-content">{children}</div>
        </main>
      </div>
      <StatusBar />
    </div>
  );
}
