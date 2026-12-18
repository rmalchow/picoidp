import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type ClientPrincipal, type ListObj, type SearchQuery } from './admin-api';
import { ClientEditor } from './client-editor';

const client = (launch_url = '') =>
  ({
    id: 'wiki', kind: 'client', name: 'wiki', client_id: 'wiki', display_name: 'Wiki', confidential: false,
    folder_id: null, permissions: ['read', 'write'], created_at: '', updated_at: '', redirect_uris: [],
    post_logout_redirect_uris: [], grant_types: ['authorization_code'], launch_url, send_groups: true, ask_every_time: false, implicit_consent: false, require_pkce: true,
    groups_format: 'name',
    logo: '', logo_url: null, require_second_factor: false, second_factor_methods: [], require_user_verification: false,
    refuse_passkey_alone: false, refuse_mail_fallback: false,
    server_requirement: { second_factor_required: true, second_factor_methods: ['totp', 'passkey'], second_factor_user_verification: false, passkey_first_factor: false, mail_fallback: false },
  }) as ClientObj;

const eng = { id: 'eng', kind: 'folder', name: 'engineering', permissions: ['read'], path: [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }] } as unknown as ListObj;
const row = (principal_id: string, principal_kind: ClientPrincipal['principal_kind']): ClientPrincipal => ({ client_id: 'wiki', principal_id, principal_kind, created_at: '' });

/** rows: the client's principal rows, newest first; readable: the objects the caller can read among them. */
async function render(rows: ClientPrincipal[], readable: ListObj[] = [], obj = client()) {
  const api = {
    session: signal(null),
    clientPrincipals: vi.fn(async (_id: string, q: { after?: string; limit?: number }) => {
      const from = q.after ? rows.findIndex((r) => r.principal_id === q.after) + 1 : 0;
      const items = rows.slice(from, from + (q.limit ?? 50));
      return { items, next: from + items.length < rows.length ? items[items.length - 1].principal_id : null, total: rows.length };
    }),
    search: vi.fn(async (_q: string, o: SearchQuery) => {
      const items = readable.filter((x) => o.ids?.includes(x.id));
      return { items, next: null, total: items.length };
    }),
    removeClientPrincipal: vi.fn(async () => obj),
  };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(ClientEditor);
  fixture.componentRef.setInput('obj', obj);
  const settle = async (ms = 0) => {
    fixture.detectChanges();
    await new Promise((r) => setTimeout(r, ms));
    fixture.detectChanges();
  };
  await settle();
  return { el: fixture.nativeElement as HTMLElement, api, settle };
}

const rowTexts = (el: HTMLElement) => [...el.querySelectorAll('li.kit-row')].map((li) => li.textContent!.replace(/\s+/g, ' ').trim());

describe('ClientEditor', () => {
  it('lists principals as chips, newest first, a folder with the folders above it and one the caller cannot read by kind alone (Principals listed, readable or not)', async () => {
    const { el, api } = await render([row('0193edit-0000-7000-8000-000000000001', 'group'), row('eng', 'folder')], [eng]);
    expect(api.clientPrincipals).toHaveBeenCalledWith('wiki', expect.objectContaining({ limit: 25 }));
    expect(api.search).toHaveBeenCalledWith('', { ids: ['0193edit-0000-7000-8000-000000000001', 'eng'], inactive: true, limit: 2 });
    const rows = rowTexts(el);
    expect(rows[0]).toContain('group');
    expect(rows[0]).toContain('not readable');
    expect(rows[1]).toContain('engineering');
    expect(rows[1]).toContain('Directory › staff');
    expect(el.querySelectorAll('li.kit-row')[0].querySelector('a.kit-chip-name')).toBeNull(); // unreadable: plain text
    expect(el.textContent).toContain('Who may sign in');
    expect(el.textContent).toContain('Identity and protocol');
    // The toolbar's two slots: the filters (start), then the pager alone (end).
    expect([...el.querySelector('.kit-card .kit-toolbar')!.children].map((c) => c.className)).toEqual(['kit-bar-start', 'kit-bar-end']);
    expect(el.querySelector('.kit-card .kit-toolbar .kit-bar-end kit-pager')).not.toBeNull();
  });

  it('holds five Protocol rows, the consent fourth as "Implicit consent" beside its label and PKCE last (Settings grouped)', async () => {
    const { el } = await render([]);
    const group = [...el.querySelectorAll('.kit-group')].find((h) => h.textContent === 'Protocol')!;
    const rows = [...group.nextElementSibling!.querySelectorAll(':scope > div')];
    expect(rows.map((d) => d.querySelector('.kit-label')!.textContent!.trim())).toEqual(['Grant types', 'Groups claim', 'Account choice', 'Consent', 'PKCE']);
    const consent = rows[3].querySelector<HTMLInputElement>('input[role=switch]')!;
    expect(consent.getAttribute('aria-label')).toBe('Implicit consent');
    expect(consent.checked).toBe(false);
    expect(rows[3].textContent).toContain('Implicit consent');
  });

  it('says that nobody may sign in to a client without principals (Nobody admitted)', async () => {
    const { el } = await render([]);
    expect(el.textContent).toContain('Nobody may sign in to wiki yet.');
  });

  it('shows the launch URL as a link opening a new tab', async () => {
    const { el } = await render([], [], client('https://wiki.idp.acmealias.org/'));
    const a = el.querySelector<HTMLAnchorElement>('a.ext')!;
    expect(a.href).toBe('https://wiki.idp.acmealias.org/');
    expect(a.target).toBe('_blank');
  });

  it('filters by kind and text from the first page (Principals filtered)', async () => {
    const { el, api, settle } = await render([row('eng', 'folder')], [eng]);
    const select = el.querySelector<HTMLSelectElement>('select[aria-label="Kind"]')!;
    select.value = 'group';
    select.dispatchEvent(new Event('change'));
    await settle();
    const input = el.querySelector<HTMLInputElement>('input[aria-label="Filter who may sign in"]')!;
    input.value = 'eng';
    input.dispatchEvent(new Event('input'));
    await settle(300);
    expect(api.clientPrincipals).toHaveBeenLastCalledWith('wiki', { q: 'eng', kinds: ['group'], after: undefined, limit: 25 });
  });

  it('removes a principal the caller cannot read (Unreadable principal shown and removed)', async () => {
    const editors = '0193edit-0000-7000-8000-000000000001';
    const { el, api, settle } = await render([row(editors, 'group'), row('eng', 'folder')], [eng]);
    const li = el.querySelectorAll('li.kit-row')[0];
    li.querySelector<HTMLButtonElement>('kit-confirm button')!.click();
    await settle();
    li.querySelector<HTMLButtonElement>('kit-confirm button.danger')!.click();
    await settle();
    expect(api.removeClientPrincipal).toHaveBeenCalledWith('wiki', editors);
    expect(api.clientPrincipals).toHaveBeenCalledTimes(2); // reloaded
  });

  it('requests one page of 25 of 60 principals (Many principals)', async () => {
    const rows = Array.from({ length: 60 }, (_, i) => row(`u${i}`, 'user'));
    const { el, api } = await render(rows);
    expect(api.clientPrincipals).toHaveBeenCalledTimes(1);
    expect(el.querySelectorAll('li.kit-row').length).toBe(25);
    expect(el.querySelector('.kit-list-foot')!.textContent!.trim()).toBe('1–25 of 60');
  });
});
