import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type MembershipRequest, type Permission, type SearchQuery } from './admin-api';
import { Approvals } from './approvals';
import { fromDateInput } from './rules';

const user = (name: string, permissions: Permission[]) => ({
  id: name, kind: 'user', name, email: `${name}@example.org`, display_name: '', permissions, approved_at: null, active: false, enabled: true,
  created_at: '2026-12-10T10:00:00Z', updated_at: '', folder_id: 'root',
});

const requests: MembershipRequest[] = [
  {
    id: 'r1', kind: 'extend', reason: '', created_at: '2026-12-11T10:00:00Z',
    group: { id: 'oc', kind: 'group', name: 'oncall', permissions: ['read', 'members'] },
    user: { id: 'carol', kind: 'user', name: 'carol', permissions: ['read'] },
    expires_at: '2027-01-31T22:59:59Z', suggested_expires_at: '2027-03-02T22:59:59Z',
  },
  {
    id: 'r2', kind: 'join', reason: '<b>urgent</b>', created_at: '2026-12-10T10:00:00Z',
    group: { id: 'fin', kind: 'group', name: 'finance', permissions: ['read', 'members'] },
    user: { id: 'alice', kind: 'user', name: 'alice', permissions: ['read'] },
  },
];

async function shown(signups = [user('nina', ['read', 'write', 'delete']), user('otto', ['read', 'write'])]) {
  const api = {
    session: signal(null),
    pending: signal(null),
    loadPending: vi.fn(async () => undefined),
    search: vi.fn(async (_q: string, o: SearchQuery) => (o.awaiting ? { items: signups, next: null, total: signups.length } : { items: [], next: null, total: 5 })),
    requests: vi.fn(async () => ({ items: requests, next: null, total: requests.length })),
    approve: vi.fn(async (id: string) => ({ ...user(id, ['read']), active: true })),
    remove: vi.fn(async () => undefined),
    approveRequest: vi.fn(async () => undefined),
    declineRequest: vi.fn(async () => undefined),
  };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(Approvals);
  fixture.detectChanges();
  const settle = async () => {
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
  };
  await settle();
  const el = fixture.nativeElement as HTMLElement;
  const rows = (card: string) => [...el.querySelectorAll<HTMLElement>(`.${card} .kit-rows > .kit-row`)];
  const button = (row: HTMLElement, text: string) => [...row.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === text);
  return { fixture, el, api, rows, button, settle };
}

describe('Approvals', () => {
  it('lists the sign-ups and the group requests', async () => {
    const { rows, api, el } = await shown();
    expect([...el.querySelectorAll('.kit-list-foot')].map((f) => f.textContent!.trim())).toEqual(['1–2 of 2', '1–2 of 2']);
    expect(api.search).toHaveBeenCalledWith('', expect.objectContaining({ kinds: ['user'], awaiting: true, permission: 'write' }));
    expect(rows('signups').map((r) => r.querySelector('.kit-chip-name')!.textContent)).toEqual(['nina', 'otto']);
    const [extend, join] = rows('requests');
    expect(extend.textContent).toContain('asks to extend');
    expect(extend.textContent).toContain('(ends 2027-01-31)');
    expect(join.textContent).toContain('asks to join');
    expect(api.loadPending).toHaveBeenCalled();
  });

  it('shows the reason as text, never as markup', async () => {
    const { rows } = await shown();
    const join = rows('requests')[1];
    expect(join.querySelector('.reason')!.textContent).toBe('“<b>urgent</b>”');
    expect(join.querySelector('b')).toBeNull();
  });

  it('offers Reject only with delete on the user', async () => {
    const { rows } = await shown();
    const [nina, otto] = rows('signups');
    expect(nina.querySelector('kit-confirm')).not.toBeNull();
    expect(otto.querySelector('kit-confirm')).toBeNull();
    expect(otto.querySelector('button[aria-label="Approve"]')).not.toBeNull();
  });

  it('approves a sign-up and reloads the numbers', async () => {
    const { rows, button, api, settle } = await shown();
    button(rows('signups')[0], 'Approve')!.click();
    await settle();
    expect(api.approve).toHaveBeenCalledWith('nina');
    expect(api.loadPending).toHaveBeenCalledTimes(2);
  });

  it('prefills an extension with the suggested day, focused, and sends that day', async () => {
    const { fixture, el, rows, button, api, settle } = await shown();
    button(rows('requests')[0], 'Approve…')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    const date = el.querySelector<HTMLInputElement>('.renew-edit input[type=date]')!;
    expect(date.value).toBe('2027-03-02');
    expect(document.activeElement).toBe(date);
    expect(el.querySelector('.renew-edit')!.textContent).not.toContain('Note');
    button(el.querySelector('.renew-edit')!, 'Approve')!.click();
    await settle();
    expect(api.approveRequest).toHaveBeenCalledWith('r1', fromDateInput('2027-03-02'), undefined);
    expect(el.querySelector('.renew-edit')).toBeNull();
  });

  it('approves a join without expiry, with its note', async () => {
    const { fixture, el, rows, button, api, settle } = await shown();
    button(rows('requests')[1], 'Approve…')!.click();
    fixture.detectChanges();
    const edit = el.querySelector<HTMLElement>('.renew-edit')!;
    expect(edit.querySelector<HTMLInputElement>('input[type=date]')!.value).toBe('');
    const note = [...edit.querySelectorAll('input')][1];
    note.value = 'Quarter end';
    note.dispatchEvent(new Event('input'));
    button(edit, 'Approve')!.click();
    await settle();
    expect(api.approveRequest).toHaveBeenCalledWith('r2', null, 'Quarter end');
  });

  it('declines after the inline confirmation', async () => {
    const { fixture, rows, button, api, settle } = await shown();
    const row = rows('requests')[1];
    button(row, 'Decline')!.click();
    fixture.detectChanges();
    expect(row.textContent).toContain("Decline alice's request for finance?");
    row.querySelector<HTMLButtonElement>('.kit-ask button.danger')!.click();
    await settle();
    expect(api.declineRequest).toHaveBeenCalledWith('r2');
    expect(api.requests).toHaveBeenCalledTimes(2);
  });

  it('says a request decided meanwhile is already decided and reloads', async () => {
    const { fixture, el, rows, button, api, settle } = await shown();
    api.declineRequest.mockRejectedValueOnce(new HttpErrorResponse({ status: 404, error: { error: 'not_found', message: 'Not found' } }));
    const row = rows('requests')[0];
    button(row, 'Decline')!.click();
    fixture.detectChanges();
    row.querySelector<HTMLButtonElement>('.kit-ask button.danger')!.click();
    await settle();
    expect(el.querySelector('.requests .kit-notice')!.textContent).toContain('Already decided');
    expect(api.requests).toHaveBeenCalledTimes(2);
  });
});
