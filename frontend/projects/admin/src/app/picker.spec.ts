import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type DirObject, type SearchQuery } from './admin-api';
import { Picker } from './picker';

const o = (name: string, kind: DirObject['kind']) => ({ id: name, kind, name, folder_id: 'root', permissions: ['read'], created_at: '', updated_at: '' }) as DirObject;

async function setup(kinds: DirObject['kind'][]) {
  const search = vi.fn(async (q: string, opts: SearchQuery) => ({ items: [o((q || 'x') + '-' + opts.kind, opts.kind!)], next: null, total: 1 }));
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), search, children: vi.fn(async () => ({ items: [], next: null, total: 0 })), object: vi.fn() } }] });
  const fixture = TestBed.createComponent(Picker);
  fixture.componentRef.setInput('kinds', kinds);
  fixture.componentRef.setInput('placeholder', 'Add…');
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const settle = async (ms = 0) => {
    await new Promise((r) => setTimeout(r, ms));
    fixture.detectChanges();
  };
  return { fixture, el, search, input: el.querySelector('input')!, settle };
}

describe('Picker', () => {
  it('opens results on focus, one bounded search per kind, then follows the typing', async () => {
    const { el, search, input, settle } = await setup(['user', 'group']);
    expect(input.placeholder).toBe('Add…');
    expect(el.querySelector('.results')).toBeNull();
    input.dispatchEvent(new Event('focus'));
    await settle();
    expect(search.mock.calls.map((c) => [c[0], c[1].kind, c[1].limit])).toEqual([['', 'user', 20], ['', 'group', 20]]);
    expect(el.querySelectorAll('.results li').length).toBe(2);
    expect(el.querySelector('.search-field > .results')).not.toBeNull(); // an overlay under the field
    input.value = 'ali';
    input.dispatchEvent(new Event('input'));
    await settle(300);
    expect(search.mock.calls.slice(2).map((c) => c[0])).toEqual(['ali', 'ali']);
    expect(el.querySelector('.results')!.textContent).toContain('ali-user');
  });

  it('closes the results on a click outside, not on one inside', async () => {
    const { el, input, settle } = await setup(['user']);
    document.body.appendChild(el);
    input.dispatchEvent(new Event('focus'));
    await settle();
    el.querySelector('.results button')!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    await settle();
    expect(el.querySelector('.results')).not.toBeNull();
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    await settle();
    expect(el.querySelector('.results')).toBeNull();
    el.remove();
  });

  it('closes the results on Escape', async () => {
    const { el, input, settle } = await setup(['user']);
    input.dispatchEvent(new Event('focus'));
    await settle();
    expect(el.querySelector('.results')).not.toBeNull();
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(el.querySelector('.results')).toBeNull();
  });
});
