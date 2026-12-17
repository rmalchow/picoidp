import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { GroupList, Groups } from './groups';
import type { AvailableGroup, MyGroup } from './me-api';

const teams = [
  { id: 'root', name: '/' },
  { id: 't', name: 'teams' },
];

const mine: MyGroup[] = [
  { id: 'eng', name: 'engineering', description: 'All engineers', path: teams, expires_at: null, request: null },
  { id: 'oc', name: 'oncall', description: 'Pager rotation', path: teams, expires_at: '2027-02-28T22:59:59Z', request: { kind: 'extend', reason: '', created_at: '2026-12-10T10:00:00Z' } },
  { id: 'wiki', name: 'wiki-editors', description: '', path: [], expires_at: '2027-01-31T22:59:59Z', request: null },
];

const available: AvailableGroup[] = [
  { id: 'fin', name: 'finance', description: 'Finance team', path: teams, request: null },
  { id: 'adm', name: 'eng-admins', description: '', path: teams, request: { kind: 'join', reason: 'x', created_at: '2026-12-10T10:00:00Z' } },
];

async function shown(which: 'mine' | 'available', q?: string) {
  TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])] });
  const fixture = TestBed.createComponent(GroupList);
  fixture.componentRef.setInput('which', which);
  if (q) fixture.componentRef.setInput('q', q);
  fixture.detectChanges();
  const http = TestBed.inject(HttpTestingController);
  const url = which === 'mine' ? '/api/me/groups' : '/api/me/groups/available';
  const req = http.expectOne((r) => r.url === url && r.params.get('limit') === '10' && !r.params.has('after'));
  expect(req.request.params.get('q')).toBe(q ?? null);
  req.flush(which === 'mine' ? { items: mine, next: null, total: 3 } : { items: available, next: 'c1', total: 30 });
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const rows = () => [...el.querySelectorAll<HTMLElement>('.kit-rows > li.kit-row')];
  const button = (row: HTMLElement, text: string) => [...row.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent!).includes(text));
  return { fixture, http, el, rows, button };
}

describe('Groups', () => {
  it('shows Your groups and Available groups as sub-tabs, /groups opening Your groups', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          {
            path: 'groups',
            component: Groups,
            children: [
              { path: 'mine', component: GroupList, data: { which: 'mine' } },
              { path: '', pathMatch: 'full', redirectTo: 'mine' },
            ],
          },
        ], withComponentInputBinding()),
      ],
    });
    const harness = await RouterTestingHarness.create('/groups');
    expect(TestBed.inject(Router).url).toBe('/groups/mine');
    const tabs = [...harness.routeNativeElement!.querySelectorAll('.kit-tabs a')].map((a) => a.textContent!.trim());
    expect(tabs).toEqual(['Your groups', 'Available groups']);
    TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/me/groups').flush({ items: [], next: null, total: 0 });
  });

  it('lists the memberships as chips with folders, description and expiry, offering an extension only where one expires', async () => {
    const { el, rows, button } = await shown('mine');
    const list = rows();
    expect(list.map((r) => r.querySelector('.kit-chip-name')!.textContent)).toEqual(['engineering', 'oncall', 'wiki-editors']);
    expect(list[0].querySelector('.kit-chip-path')!.textContent!.replace(/\s+/g, ' ').trim()).toBe('Directory › teams');
    expect(list[0].querySelector('.kit-chip-l3')!.textContent).toBe('All engineers');
    expect(list[2].querySelector('.kit-chip-l3.none')!.textContent).toBe('no description');
    expect(list[2].textContent).toContain('Expires 2027-01-31');
    expect(button(list[0], 'Request extension')).toBeUndefined();
    expect(button(list[2], 'Request extension')).toBeDefined();
    expect(list[1].textContent).toContain('Extension requested');
    expect(button(list[1], 'Withdraw')).toBeDefined();
    expect(el.querySelector('.kit-list-foot')!.textContent).toContain('1–3 of 3');
  });

  it('lists the available groups, an open request as requested with Withdraw', async () => {
    const { rows, button } = await shown('available');
    const list = rows();
    expect(button(list[0], 'Apply')).toBeDefined();
    expect(list[1].textContent).toContain('Requested');
    expect(button(list[1], 'Apply')).toBeUndefined();
  });

  it('applies with the typed reason and shows the request in place', async () => {
    const { fixture, http, el, rows, button } = await shown('available');
    button(rows()[0], 'Apply')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const input = el.querySelector<HTMLInputElement>('.kit-ask input')!;
    expect(document.activeElement).toBe(input);
    expect(input.maxLength).toBe(200);
    input.value = 'Quarter-end help';
    input.dispatchEvent(new Event('input'));
    el.querySelector<HTMLButtonElement>('.kit-ask button[type=submit]')!.click();
    const req = http.expectOne({ method: 'POST', url: '/api/me/groups/fin/request' });
    expect(req.request.body).toEqual({ kind: 'join', reason: 'Quarter-end help' });
    req.flush({ kind: 'join', reason: 'Quarter-end help', created_at: '2026-12-12T10:00:00Z' }, { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('.kit-ask')).toBeNull();
    expect(rows()[0].textContent).toContain('Requested');
    expect(button(rows()[0], 'Withdraw')).toBeDefined();
  });

  it('shows a refusal beside the row', async () => {
    const { fixture, http, el, rows, button } = await shown('mine');
    button(rows()[2], 'Request extension')!.click();
    fixture.detectChanges();
    el.querySelector<HTMLButtonElement>('.kit-ask button[type=submit]')!.click();
    const req = http.expectOne({ method: 'POST', url: '/api/me/groups/wiki/request' });
    expect(req.request.body).toEqual({ kind: 'extend', reason: '' });
    req.flush({ error: 'requested', message: 'A request is already open.' }, { status: 409, statusText: 'Conflict' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('.kit-ask .kit-field-error')!.textContent).toContain('A request for this group is already open.'); // by its code, in the current language
  });

  it('withdraws a request with DELETE and offers Apply again', async () => {
    const { fixture, http, rows, button } = await shown('available');
    button(rows()[1], 'Withdraw')!.click();
    http.expectOne({ method: 'DELETE', url: '/api/me/groups/adm/request' }).flush(null, { status: 204, statusText: 'No Content' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(button(rows()[1], 'Apply')).toBeDefined();
    http.verify();
  });

  it('pages forward by the cursor, 10 a page', async () => {
    const { fixture, http, el, rows } = await shown('available');
    expect(el.querySelector<HTMLSelectElement>('idp-pager select')!.value).toBe('10');
    el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    http
      .expectOne((r) => r.url === '/api/me/groups/available' && r.params.get('after') === 'c1')
      .flush({ items: [{ id: 'ops', name: 'ops', description: '', path: [], request: null }], next: null, total: 3 });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(rows().map((r) => r.querySelector('.kit-chip-name')!.textContent)).toEqual(['ops']);
  });

  it('searches by the URL text, an empty result offering to clear it', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])] });
    const fixture = TestBed.createComponent(GroupList);
    fixture.componentRef.setInput('which', 'mine');
    fixture.componentRef.setInput('q', 'zz');
    fixture.detectChanges();
    TestBed.inject(HttpTestingController)
      .expectOne((r) => r.url === '/api/me/groups' && r.params.get('q') === 'zz')
      .flush({ items: [], next: null, total: 0 });
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('.kit-empty')!.textContent).toContain('No group matches “zz”.');
    expect([...el.querySelectorAll('.kit-empty button')].map((b) => b.textContent)).toEqual(['Clear search']);
  });
});
