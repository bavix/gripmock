// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { SlideOver } from './SlideOver';

afterEach(cleanup);

describe('SlideOver', () => {
  it('keeps a closed panel out of the accessibility tree', () => {
    render(<SlideOver open={false} onClose={() => {}} title="Import stubs"><button>Choose file</button></SlideOver>);

    expect(screen.queryByRole('dialog', { name: 'Import stubs' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Choose file' })).not.toBeInTheDocument();
    expect(document.body.querySelector('[aria-hidden="true"]')?.parentElement?.parentElement).toBe(document.body);
  });

  it('exposes an open panel and its controls', () => {
    render(<SlideOver open onClose={() => {}} title="Import stubs"><button>Choose file</button></SlideOver>);

    expect(screen.getByRole('dialog', { name: 'Import stubs' })).toBeVisible();
    expect(screen.getByRole('button', { name: 'Choose file' })).toBeVisible();
  });
});
