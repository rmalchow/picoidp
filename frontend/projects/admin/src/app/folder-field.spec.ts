import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type Ref } from './admin-api';
import { FolderField } from './folder-field';

const staff = { id: 'staff', kind: 'folder', name: 'staff' } as Ref;

function setup(value: Ref | null) {
  const api = { session: signal(null), search: vi.fn(async () => ({ items: [], next: null })), children: vi.fn(async () => ({ items: [], next: null, total: 0 })) };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(FolderField);
  fixture.componentRef.setInput('value', value);
  fixture.componentRef.setInput('label', 'Sign-up folder');
  fixture.detectChanges();
  return { fixture, el: fixture.nativeElement as HTMLElement };
}

describe('FolderField', () => {
  it('reads "No folder selected" when empty, with no tree to browse', () => {
    const { el } = setup(null);
    expect(el.querySelector<HTMLInputElement>('input')!.placeholder).toBe('No folder selected');
    expect(el.textContent).not.toContain('Browse');
  });

  it('shows the folder with × to clear it, and searches for another on a click', () => {
    const { fixture, el } = setup(staff);
    expect(el.querySelector('.chip-name')!.textContent).toContain('staff');
    const cleared = vi.fn();
    fixture.componentInstance.cleared.subscribe(cleared);
    el.querySelector<HTMLButtonElement>('button[aria-label="Clear Sign-up folder"]')!.click();
    expect(cleared).toHaveBeenCalled();
    el.querySelector<HTMLElement>('.box')!.click();
    fixture.detectChanges();
    expect(el.querySelector<HTMLInputElement>('input')!.placeholder).toBe('Search folders…');
  });
});
