import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Groups } from './groups';
import type { AvailableGroup, MyGroup } from './me-api';

const mine: MyGroup[] = [
  { id: 'eng', name: 'engineering', description: 'All engineers', expires_at: null, request: null },
  { id: 'oc', name: 'oncall', description: 'Pager rotation', expires_at: '2027-02-28T22:59:59Z', request: { kind: 'extend', reason: '', created_at: '2026-12-10T10:00:00Z' } },
  { id: 'wiki', name: 'wiki-editors', description: '', expires_at: '2027-01-31T22:59:59Z', request: null },
];

const available: AvailableGroup[] = [
  { id: 'fin', name: 'finance', description: 'Finance team', request: null },
  { id: 'adm', name: 'eng-admins', description: '', request: { kind: 'join', reason: 'x', created_at: '2026-12-10T10:00:00Z' } },
];

async function shown(next: string | null = null) {
  TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
  const fixture = TestBed.createComponent(Groups);
  const http = TestBed.inject(HttpTestingController);
  http.expectOne('/api/me/groups').flush(mine);
  http.expectOne((r) => r.url === '/api/me/groups/available' && r.params.get('limit') === '25' && !r.params.has('after')).flush({ items: available, next, total: 30 });
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const rows = (list: string) => [...el.querySelectorAll<HTMLElement>(`.${list} > li:not(.ask):not(.row-error)`)];
  const button = (row: HTMLElement, text: string) => [...row.querySelectorAll('button')].find((b) => b.textContent!.includes(text));
  return { fixture, http, el, rows, button };
}

describe('Groups', () => {
  it('lists the memberships with their expiry, offering an extension only where one expires', async () => {
    const { rows, button } = await shown();
    const list = rows('mine');
    expect(list.map((r) => r.querySelector('strong')!.textContent)).toEqual(['engineering', 'oncall', 'wiki-editors']);
    expect(list[2].textContent).toContain('until 2027-01-31');
    expect(button(list[0], 'Request extension')).toBeUndefined();
    expect(button(list[2], 'Request extension')).toBeDefined();
    expect(list[1].textContent).toContain('Extension requested');
    expect(button(list[1], 'Withdraw')).toBeDefined();
  });

  it('lists the available groups, an open request as requested with Withdraw', async () => {
    const { rows, button } = await shown();
    const list = rows('available');
    expect(button(list[0], 'Apply')).toBeDefined();
    expect(list[1].textContent).toContain('Requested');
    expect(button(list[1], 'Apply')).toBeUndefined();
  });

  it('applies with the typed reason and shows the request in place', async () => {
    const { fixture, http, el, rows, button } = await shown();
    button(rows('available')[0], 'Apply')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const input = el.querySelector<HTMLInputElement>('.ask input')!;
    expect(document.activeElement).toBe(input);
    expect(input.maxLength).toBe(200);
    input.value = 'Quarter-end help';
    input.dispatchEvent(new Event('input'));
    el.querySelector<HTMLButtonElement>('.ask button[type=submit]')!.click();
    const req = http.expectOne({ method: 'POST', url: '/api/me/groups/fin/request' });
    expect(req.request.body).toEqual({ kind: 'join', reason: 'Quarter-end help' });
    req.flush({ kind: 'join', reason: 'Quarter-end help', created_at: '2026-12-12T10:00:00Z' }, { status: 201, statusText: 'Created' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('.ask')).toBeNull();
    expect(rows('available')[0].textContent).toContain('Requested');
    expect(button(rows('available')[0], 'Withdraw')).toBeDefined();
  });

  it('shows a refusal beside the row', async () => {
    const { fixture, http, el, rows, button } = await shown();
    button(rows('mine')[2], 'Request extension')!.click();
    fixture.detectChanges();
    el.querySelector<HTMLButtonElement>('.ask button[type=submit]')!.click();
    const req = http.expectOne({ method: 'POST', url: '/api/me/groups/wiki/request' });
    expect(req.request.body).toEqual({ kind: 'extend', reason: '' });
    req.flush({ error: 'requested', message: 'A request is already open.' }, { status: 409, statusText: 'Conflict' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('.ask .kit-field-error')!.textContent).toContain('A request is already open.');
  });

  it('withdraws a request with DELETE and offers Apply again', async () => {
    const { fixture, http, rows, button } = await shown();
    button(rows('available')[1], 'Withdraw')!.click();
    http.expectOne({ method: 'DELETE', url: '/api/me/groups/adm/request' }).flush(null, { status: 204, statusText: 'No Content' });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(button(rows('available')[1], 'Apply')).toBeDefined();
    http.verify();
  });

  it('appends the next page on Show more', async () => {
    const { fixture, http, el, rows } = await shown('c1');
    [...el.querySelectorAll('button')].find((b) => b.textContent!.includes('Show more'))!.click();
    http
      .expectOne((r) => r.url === '/api/me/groups/available' && r.params.get('after') === 'c1')
      .flush({ items: [{ id: 'ops', name: 'ops', description: '', request: null }], next: null, total: 3 });
    await fixture.whenStable();
    fixture.detectChanges();
    expect(rows('available').map((r) => r.querySelector('strong')!.textContent)).toEqual(['finance', 'eng-admins', 'ops']);
    expect(el.textContent).not.toContain('Show more');
  });
});
