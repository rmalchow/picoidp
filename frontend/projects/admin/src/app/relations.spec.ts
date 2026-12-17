import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AdminApi, type DirObject, type GroupObj, type SearchQuery } from './admin-api';
import { Picker } from './picker';
import { Relations } from './relations';

const group = { id: 'g', kind: 'group', name: 'wiki-editors', description: '', folder_id: 'root', permissions: ['read', 'members'], created_at: '', updated_at: '' } as GroupObj;
const nina = { id: 'nina', kind: 'user', name: 'nina', permissions: ['read'] } as unknown as DirObject;

interface Entry {
  member: { id: string };
  expires_at: string | null;
  note: string;
  /** The caller cannot read the member: the resolving search leaves it out. */
  unreadable?: boolean;
}

async function setup(entries: Entry[] = []) {
  const items = entries.map((e, i) => ({ id: `m${i}`, group_id: 'g', member_user_id: e.member.id, expires_at: e.expires_at, note: e.note, created_at: '' }));
  const readable = entries.filter((e) => !e.unreadable).map((e) => e.member);
  const api = {
    session: signal(null),
    members: vi.fn(async () => ({ items, next: null, total: items.length })),
    search: vi.fn(async (_q: string, o: SearchQuery) => {
      const found = readable.filter((m) => o.ids?.includes(m.id));
      return { items: found, next: null, total: found.length };
    }),
  };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(Relations);
  fixture.componentRef.setInput('mode', 'members');
  fixture.componentRef.setInput('obj', group);
  fixture.detectChanges();
  await fixture.whenStable();
  await new Promise((r) => setTimeout(r));
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const buttons = () => [...el.querySelectorAll<HTMLButtonElement>('.kit-add-row button')].map((b) => b.textContent!.trim());
  return { fixture, el, buttons, api };
}

describe('Relations memberships', () => {
  it("offers the groups the user is not in, asked of the server, so a group just left is offered again", async () => {
    const user = { id: 'u', kind: 'user', name: 'nina', permissions: ['read'] } as unknown as DirObject;
    const api = {
      session: signal(null),
      memberships: vi.fn(async () => ({ items: [], next: null, total: 0 })),
      search: vi.fn(async () => ({ items: [], next: null, total: 1 })),
    };
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
    const fixture = TestBed.createComponent(Relations);
    fixture.componentRef.setInput('mode', 'memberships');
    fixture.componentRef.setInput('obj', user);
    fixture.detectChanges();
    await fixture.whenStable();
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
    const picker = fixture.debugElement.query(By.directive(Picker)).componentInstance as Picker;
    expect(picker.listedIn()).toEqual({ member: 'u' });
    expect(picker.exclude()).toEqual([]);
  });
});

describe('Relations add row', () => {
  it('ends the list with only the search until a pick, then the form with Cancel and Add bottom right', async () => {
    const { fixture, el, buttons } = await setup();
    const row = el.querySelector('.kit-add-row')!;
    expect(row).toBe(el.querySelector('section')!.querySelector('.kit-rows ~ .kit-add-row'));
    expect(row.querySelector('input')!.placeholder).toBe('Add…');
    expect(row.querySelector('input[type=date]')).toBeNull();
    expect(buttons()).toEqual([]);
    fixture.debugElement.query(By.directive(Picker)).componentInstance.picked.emit(nina);
    fixture.detectChanges();
    expect(row.textContent).toContain('nina');
    // the picked chips come first, then the search, then expiry and note
    expect([...row.children].map((c) => c.tagName.toLowerCase()).slice(0, 2)).toEqual(['ul', 'idp-picker']);
    expect(row.querySelector('input[type=date]')).not.toBeNull();
    expect([...row.querySelectorAll('.kit-form-foot button')].map((b) => b.textContent!.trim())).toEqual(['Cancel', 'Add']);
    (row.querySelector('.kit-form-foot button.ghost') as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(row.querySelector('input[type=date]')).toBeNull();
    expect(row.textContent).not.toContain('nina');
  });

  it("shows a member's factor kinds", async () => {
    const walter = { id: 'w', kind: 'user', name: 'walter', permissions: ['read'], factors: { totp: true, passkeys: 2 } };
    const { el } = await setup([{ member: walter, expires_at: null, note: '' }]);
    expect([...el.querySelectorAll('.kit-rows idp-chip .kit-pill')].map((p) => p.textContent!.trim())).toEqual(['TOTP', 'Passkey ×2']);
  });

  it("keeps the member's pills on its chip and the entry's expiry and note in the entry column", async () => {
    const erin = { id: 'e', kind: 'user', name: 'erin', permissions: ['read'], factors: { totp: false, passkeys: 1 } };
    const { el } = await setup([{ member: erin, expires_at: '2027-03-31T23:59:59Z', note: 'Temporary' }]);
    const row = el.querySelector('.kit-rows .kit-row')!;
    expect([...row.querySelectorAll('idp-chip .kit-pill')].map((p) => p.textContent!.trim())).toEqual(['Passkey']);
    const entry = row.querySelector('.kit-row-meta.entry')!;
    expect([...entry.children].map((c) => c.textContent!.trim())).toEqual([expect.stringMatching(/^until /), 'Temporary']);
    expect(entry.textContent).not.toContain('Passkey');
  });

  it('marks a member whose email is not verified', async () => {
    const xena = { id: 'x', kind: 'user', name: 'xena', permissions: ['read'], factors: { totp: true, passkeys: 0 }, email_verified: false };
    const { el } = await setup([{ member: xena, expires_at: null, note: '' }]);
    expect([...el.querySelectorAll('.kit-rows idp-chip .kit-pill')].map((p) => p.textContent!.trim())).toEqual(['TOTP', 'Unverified']);
  });

  it('fetches members with the page size', async () => {
    const { api } = await setup();
    expect(api.members).toHaveBeenCalledWith('g', expect.objectContaining({ limit: 25 }));
  });

  it('resolves a page of membership rows with one search by id, inactive users included', async () => {
    const alice = { id: 'a', kind: 'user', name: 'alice', permissions: ['read'] };
    const bob = { id: 'b', kind: 'user', name: 'bob', permissions: ['read'] };
    const { api, el } = await setup([{ member: alice, expires_at: null, note: '' }, { member: bob, expires_at: null, note: '' }]);
    expect(api.search).toHaveBeenCalledTimes(1);
    expect(api.search).toHaveBeenCalledWith('', { ids: ['a', 'b'], inactive: true, limit: 2 });
    expect([...el.querySelectorAll('.kit-rows .kit-chip-name')].map((n) => n.textContent!.trim())).toEqual(['alice', 'bob']);
  });

  it('shows a member the caller cannot read by kind alone, with its entry and Remove but no Renew (Unreadable member)', async () => {
    const uma = { id: '0193abcd-0000-7000-8000-000000000001' };
    const { el } = await setup([{ member: uma, expires_at: '2027-03-31T23:59:59Z', note: 'Temporary', unreadable: true }]);
    const row = el.querySelector('.kit-rows .kit-row')!;
    const text = row.textContent!.replace(/\s+/g, ' ');
    expect(text).toContain('user');
    expect(text).toContain('0193abcd');
    expect(text).toContain('not readable');
    expect(text).toContain('Temporary');
    expect(row.querySelector('a.kit-chip-name')).toBeNull();
    expect(row.querySelector('button[title="Renew"]')).toBeNull();
    expect(row.querySelector('kit-confirm')).not.toBeNull();
  });
});
