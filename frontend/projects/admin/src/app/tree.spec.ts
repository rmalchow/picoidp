import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import type { ListObj } from './admin-api';
import { Tree } from './tree';
import { TreeStore } from './tree-store';

describe('Tree', () => {
  it('shows a failed expand and closes the folder again', async () => {
    const staff = { id: 'staff', kind: 'folder', name: 'staff', permissions: ['read'] } as unknown as ListObj;
    const load = vi.fn(async () => {
      throw new HttpErrorResponse({ status: 500, error: { error: 'internal', message: 'The folder could not be loaded.' } });
    });
    TestBed.configureTestingModule({ providers: [{ provide: TreeStore, useValue: { children: signal(new Map()), load } }] });
    const fixture = TestBed.createComponent(Tree);
    const expanded = signal<ReadonlySet<string>>(new Set());
    fixture.componentRef.setInput('nodes', [staff]);
    fixture.componentRef.setInput('expanded', expanded);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    el.querySelector<HTMLButtonElement>('.twist')!.click();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    expect(load).toHaveBeenCalledWith('staff');
    expect(el.querySelector('[role=alert]')!.textContent).toContain('Something went wrong. Please try again.');
    expect(expanded().has('staff')).toBe(false);
    expect(el.querySelector('.twist')!.getAttribute('aria-expanded')).toBe('false');
  });
});
