import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import type { DirObject } from './admin-api';
import { LiveSearch } from './live-search';

const alice = { id: 'alice', kind: 'user', name: 'alice', email: 'alice@example.org', active: true } as DirObject;
const admins = { id: 'admins', kind: 'group', name: 'admins' } as DirObject;
const pause = () => new Promise((r) => setTimeout(r, 300));

function setup() {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  const http = TestBed.inject(HttpTestingController);
  const router = TestBed.inject(Router);
  const fixture = TestBed.createComponent(LiveSearch);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const input = el.querySelector('input')!;
  const type = (v: string) => {
    input.value = v;
    input.dispatchEvent(new Event('input'));
  };
  const key = (k: string) => input.dispatchEvent(new KeyboardEvent('keydown', { key: k, cancelable: true }));
  return { http, router, fixture, el, type, key };
}

describe('LiveSearch', () => {
  it('closes its results on a click outside, not on one inside', async () => {
    const { http, el, type, fixture } = setup();
    type('ali');
    await pause();
    http.expectOne((r) => r.url === '/api/search').flush({ items: [alice] });
    await fixture.whenStable();
    fixture.detectChanges();
    el.querySelector('[role=option]')!.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    fixture.detectChanges();
    expect(el.querySelector('[role=listbox]')).not.toBeNull();
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    fixture.detectChanges();
    expect(el.querySelector('[role=listbox]')).toBeNull();
  });

  it('asks nothing below 2 characters', async () => {
    const { http, el, type, fixture } = setup();
    type('a');
    await pause();
    fixture.detectChanges();
    http.expectNone(() => true);
    expect(el.querySelector('[role=listbox]')).toBeNull();
  });

  it('shows matches while typing and opens the highlighted one on Enter', async () => {
    const { http, router, el, type, key, fixture } = setup();
    const nav = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    type('ad');
    type('adm'); // only the last keystroke is searched
    await pause();
    http.expectOne('/api/search?q=adm&inactive=1&limit=8').flush({ items: [alice, admins] });
    await new Promise((r) => setTimeout(r)); // the search's promise chain settles
    await fixture.whenStable();
    fixture.detectChanges();
    const options = el.querySelectorAll('[role=option]');
    expect(options.length).toBe(3); // two matches and "All results"
    expect(options[0].textContent).toContain('alice@example.org');
    key('ArrowDown'); // typing makes the first match active; one arrow reaches the second
    key('Enter');
    expect(nav).toHaveBeenCalledWith(['/objects', 'admins', 'attributes']);
    fixture.detectChanges();
    expect(el.querySelector('[role=listbox]')).toBeNull();
    expect(el.querySelector('input')!.value).toBe('');
    http.verify();
  });

  it('opens the search page on Enter without a highlighted match', async () => {
    const { http, router, type, key } = setup();
    const nav = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    type('alice');
    key('Enter');
    expect(nav).toHaveBeenCalledWith(['/search'], { queryParams: { q: 'alice' } });
    await pause();
    http.expectNone((r) => r.url === '/api/search' && r.params.get('q') === 'alice'); // the pending search was dropped
  });
});
