import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { Ref } from './admin-api';
import { Chip } from './chip';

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
  it('a readable user: name links, email, complete path from Directory', () => {
    const el = render({ id: 'alice', kind: 'user', name: 'alice', email: 'alice@x', permissions: ['read'], path, display_name: 'Alice Smith' }, 'list');
    expect(el.querySelector('a.chip-name')!.getAttribute('href')).toBe('/objects/alice/attributes');
    expect(el.querySelector('.chip-email')!.textContent).toBe('alice@x');
    expect(el.querySelector('.chip-path')!.textContent!.replace(/\s+/g, ' ').trim()).toBe('Directory › staff › engineering');
    expect(el.querySelectorAll('.chip-path a').length).toBe(3);
    expect(el.querySelector('.chip-l3')!.textContent).toBe('Alice Smith');
  });

  it('an unreadable reference: plain name, no path line', () => {
    const el = render({ id: 'uma', kind: 'user', name: 'uma', permissions: [] });
    expect(el.querySelector('a')).toBeNull();
    expect(el.querySelector('.chip-name')!.getAttribute('title')).toBe('You cannot open this object');
    expect(el.querySelector('.chip-path')).toBeNull();
  });

  it('marks disabled, expired and expiring users; a group without description says so', () => {
    expect(render({ id: 'a', kind: 'user', name: 'a', enabled: false, active: false }).textContent).toContain('Disabled');
    TestBed.resetTestingModule();
    expect(render({ id: 'y', kind: 'user', name: 'y', enabled: true, active: false, expires_at: '2027-03-31T00:00:00Z' }).textContent).toContain('Expired 2027-03-31');
    TestBed.resetTestingModule();
    expect(render({ id: 'z', kind: 'user', name: 'z', enabled: true, active: true, expires_at: '2027-06-30T00:00:00Z' }).textContent).toContain('Expires 2027-06-30');
    TestBed.resetTestingModule();
    expect(render({ id: 'g', kind: 'group', name: 'g', description: '' }, 'list').querySelector('.chip-l3.none')!.textContent).toBe('no description');
  });
});
