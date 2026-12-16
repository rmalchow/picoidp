import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { Ref } from './admin-api';
import { Chip, marksOf } from './chip';

function render(obj: Ref, size: 'list' | 'compact' = 'compact'): HTMLElement {
  TestBed.configureTestingModule({ providers: [provideRouter([])] });
  const f = TestBed.createComponent(Chip);
  f.componentRef.setInput('obj', obj);
  f.componentRef.setInput('size', size);
  f.detectChanges();
  return f.nativeElement as HTMLElement;
}

const path = [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }, { id: 'eng', name: 'engineering' }];

describe('Chip', () => {
  it('a readable user in a list: display name links, username and email below, complete path from Directory', () => {
    const el = render({ id: 'alice', kind: 'user', name: 'alice', email: 'alice@x', permissions: ['read'], path, display_name: 'Alice Smith' }, 'list');
    expect(el.querySelector('a.kit-chip-name')!.getAttribute('href')).toBe('/objects/alice/attributes');
    expect(el.querySelector('a.kit-chip-name')!.textContent).toBe('Alice Smith');
    expect(el.querySelector('.kit-chip-path')!.textContent!.replace(/\s+/g, ' ').trim()).toBe('Directory › staff › engineering');
    expect(el.querySelectorAll('.kit-chip-path a').length).toBe(3);
    expect(el.querySelector('.kit-chip-l3')!.textContent).toBe('alice · alice@x');
  });

  it('a compact user: username and email on one line; readable: no refusal title', () => {
    const el = render({ id: 'alice', kind: 'user', name: 'alice', email: 'alice@x', permissions: ['read'] });
    expect(el.querySelector('.kit-chip-email')!.textContent).toBe('alice@x');
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const f = TestBed.createComponent(Chip);
    f.componentRef.setInput('obj', { id: 'alice', kind: 'user', name: 'alice', permissions: ['read'] });
    f.componentRef.setInput('link', false);
    f.detectChanges();
    expect((f.nativeElement as HTMLElement).querySelector('.kit-chip-name')!.getAttribute('title')).toBeNull();
  });

  it('an unreadable reference: plain name, no path line', () => {
    const el = render({ id: 'uma', kind: 'user', name: 'uma', permissions: [] });
    expect(el.querySelector('a')).toBeNull();
    expect(el.querySelector('.kit-chip-name')!.getAttribute('title')).toBe('You cannot open this object');
    expect(el.querySelector('.kit-chip-path')).toBeNull();
  });

  it('marks disabled, expired and expiring users; a group without description says so', () => {
    expect(render({ id: 'a', kind: 'user', name: 'a', enabled: false, active: false }).textContent).toContain('Disabled');
    TestBed.resetTestingModule();
    expect(render({ id: 'y', kind: 'user', name: 'y', enabled: true, active: false, expires_at: '2027-03-31T21:59:59Z' }).textContent).toContain('Expired 2027-03-31');
    TestBed.resetTestingModule();
    expect(render({ id: 'z', kind: 'user', name: 'z', enabled: true, active: true, expires_at: '2027-06-30T21:59:59Z' }).textContent).toContain('Expires 2027-06-30');
    TestBed.resetTestingModule();
    expect(render({ id: 'g', kind: 'group', name: 'g', description: '' }, 'list').querySelector('.kit-chip-l3.none')!.textContent).toBe('no description');
  });

  it('marks a user awaiting approval, after Disabled and before expiry, without dimming', () => {
    const el = render({ id: 'n', kind: 'user', name: 'nina', enabled: true, active: false, approved_at: null });
    expect(el.textContent).toContain('Awaiting approval');
    expect(el.classList.contains('off')).toBe(false);
    expect(marksOf({ id: 'n', kind: 'user', enabled: false, approved_at: null })).toEqual([{ text: 'Disabled', tone: 'bad' }]);
    expect(marksOf({ id: 'n', kind: 'user', enabled: true, active: false, approved_at: null, expires_at: '2026-01-01T00:00:00Z' })).toEqual([
      { text: 'Awaiting approval', tone: 'warn' },
    ]);
    expect(marksOf({ id: 'a', kind: 'user', enabled: true, active: true, approved_at: '2026-12-01T00:00:00Z' })).toEqual([]);
    expect(marksOf({ id: 'a', kind: 'user', enabled: true, active: true })).toEqual([]); // a reference without the field
  });
});
