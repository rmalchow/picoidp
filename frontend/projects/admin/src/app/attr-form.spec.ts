import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi } from './admin-api';
import { AttrForm } from './attr-form';
import { CLIENT_FIELDS, USER_FIELDS } from './fields';

function render(fields: typeof USER_FIELDS, obj: object) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null) } }] });
  const fixture = TestBed.createComponent(AttrForm);
  fixture.componentRef.setInput('title', 'User');
  fixture.componentRef.setInput('fields', fields);
  fixture.componentRef.setInput('obj', obj);
  fixture.componentRef.setInput('editable', true);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  /** Per field cell: its classes, its label, and the classes of the box or control under the label. */
  const layout = () =>
    [...el.querySelectorAll('.adm-fields > div')].map((d) => [d.className, d.querySelector('.adm-label')!.textContent!.replace('*', '').trim(), d.children[1].tagName === 'DIV' ? d.children[1].className : 'control']);
  const edit = () => {
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
    fixture.detectChanges();
  };
  return { el, layout, edit, fixture };
}

const alice = { id: 'alice', username: 'alice', email: 'a@x', enabled: false, active: false, second_factor: true, factors: { totp: true, passkeys: 0 }, expires_at: null };

describe('AttrForm', () => {
  it('shows editable booleans as toggles, read-only when not editing; states as pills in both modes', () => {
    const { el, edit } = render(USER_FIELDS, alice);
    const switches = () => [...el.querySelectorAll<HTMLInputElement>('input[role=switch]')].map((s) => [s.getAttribute('aria-label'), s.checked, s.disabled]);
    const pills = () => [...el.querySelectorAll<HTMLElement>('.adm-fields .pill')].map((p) => [p.textContent!.trim(), [...p.classList].sort().join(' '), p.title]);
    expect(switches()).toEqual([['Enabled', false, true]]);
    expect(pills()).toEqual([['Inactive', 'bad pill', 'Disabled']]);
    expect(el.textContent).not.toContain('Second factor');
    edit();
    expect(switches()).toEqual([['Enabled', false, false]]);
    expect(pills()).toEqual([['Inactive', 'bad pill', 'Disabled']]);
  });

  it('marks an unverified email beside its label in both modes, with nothing to change it', () => {
    const { el, edit } = render(USER_FIELDS, { ...alice, email_verified: false });
    const emailCell = () => [...el.querySelectorAll('.adm-fields > div')].find((d) => d.querySelector('.adm-label')!.textContent!.startsWith('Email'))!;
    const mark = () => emailCell().querySelector<HTMLElement>('.adm-label .pill');
    expect(mark()?.textContent!.trim()).toBe('Unverified');
    expect(mark()?.title).toBe('The address has not been confirmed since it was last set');
    edit();
    expect(mark()?.textContent!.trim()).toBe('Unverified');
    expect(emailCell().querySelectorAll('input').length).toBe(1); // the address itself, no flag control
    TestBed.resetTestingModule();
    const verified = render(USER_FIELDS, { ...alice, email_verified: true });
    expect(verified.el.querySelector('.adm-label .pill')).toBeNull();
  });

  it("shows an active user and a client's type as pills", () => {
    const { el } = render(USER_FIELDS, { ...alice, enabled: true, active: true });
    expect([...el.querySelectorAll('.adm-fields .pill')].map((p) => [p.textContent!.trim(), [...p.classList].sort().join(' '), p.getAttribute('title')])).toEqual([['Active', 'ok pill', null]]);
    TestBed.resetTestingModule();
    const c = render(CLIENT_FIELDS, { id: 'c', client_id: 'wiki', confidential: true, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true });
    expect([...c.el.querySelectorAll('.adm-fields .pill')].map((p) => p.textContent!.trim())).toEqual(['Confidential']);
  });

  it('keeps the layout on edit: the same groups, cells, labels and order', () => {
    const { el, layout, edit } = render(USER_FIELDS, alice);
    const groups = () => [...el.querySelectorAll('.adm-group')].map((h) => h.textContent);
    const before = layout();
    expect(groups()).toEqual(['Identity', 'Account']);
    expect(before.map((c) => c[1])).toEqual(['Username', 'Email', 'Display name', 'Given name', 'Family name', 'Enabled', 'Active', 'Expires']);
    expect(before.map((c) => c[0])).toEqual(['', '', 'wide', '', '', '', '', '']); // given and family name share a row
    edit();
    expect(groups()).toEqual(['Identity', 'Account']);
    expect(layout().map((c) => [c[0], c[1]])).toEqual(before.map((c) => [c[0], c[1]]));
    // the hint keeps its line in both modes, unseen when not editing
    expect(el.querySelectorAll('.hint').length).toBe(1);
  });

  it('shows URL lists as one row per URL, label on the left; editing adds remove buttons and an add row', () => {
    const { el, edit } = render(CLIENT_FIELDS, { id: 'c', client_id: 'wiki', confidential: false, redirect_uris: ['https://a/cb', 'https://b/cb'], post_logout_redirect_uris: [], grant_types: [] });
    const cell = () => [...el.querySelectorAll('.adm-fields > .split')].find((d) => d.querySelector('.adm-label')!.textContent!.includes('Redirect URIs'))!;
    const empty = () => [...el.querySelectorAll('.adm-fields > .split')].find((d) => d.querySelector('.adm-label')!.textContent!.includes('Post-logout'))!;
    expect([...cell().querySelectorAll('.adm-line')].map((l) => l.textContent!.trim())).toEqual(['https://a/cb', 'https://b/cb']);
    expect(cell().querySelectorAll('.adm-box.out').length).toBe(2); // faint outlines in view
    expect(cell().querySelector('button')).toBeNull();
    expect(empty().querySelectorAll('.adm-line').length).toBe(1);
    expect(empty().textContent).toContain('—');
    expect(el.querySelector('textarea')).toBeNull();
    edit();
    expect(cell().querySelectorAll('.adm-line').length).toBe(3);
    expect([...cell().querySelectorAll('button')].map((b) => b.getAttribute('title'))).toEqual(['Remove', 'Remove', 'Add']);
  });

  it('groups a client as Identity, URLs, Grant types, Protocol, Lifetimes; Groups format is disabled while groups are not sent', () => {
    const { el, edit, fixture } = render(CLIENT_FIELDS, { id: 'c', client_id: 'wiki', confidential: false, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: false, groups_format: 'name' });
    expect([...el.querySelectorAll('.adm-group')].map((h) => h.textContent)).toEqual(['Identity', 'URLs', 'Grant types', 'Protocol', 'Lifetimes']);
    // The grant types are named by their heading alone (no label of their own): skipped here.
    const heads = [...el.querySelectorAll('.adm-fields')].flatMap((g) => g.querySelector('.adm-label')?.textContent?.trim() ?? []);
    expect(heads).toEqual(['Client id', 'Launch URL', 'Groups claim', 'Access token (s)']);
    // Groups claim: one cell holding the switch and the format, no cell of its own for the format
    const labels = [...el.querySelectorAll('.adm-label')].map((l) => l.textContent!.trim());
    expect(labels).toContain('Groups claim');
    expect(labels).not.toContain('Groups format');
    const cell = () => [...el.querySelectorAll('.adm-fields > div')].find((d) => d.querySelector('.adm-label')?.textContent?.includes('Groups claim'))!;
    expect(cell().querySelector('.adm-pair input[role=switch]')!.getAttribute('aria-label')).toBe('Send groups claim');
    expect(cell().querySelector('.adm-pair .adm-box.out.dim')!.textContent!.trim()).toBe('Name');
    edit();
    const select = cell().querySelector<HTMLSelectElement>('.adm-pair select')!;
    expect(select.disabled).toBe(true);
    el.querySelector<HTMLInputElement>('input[role=switch][aria-label="Send groups claim"]')!.click();
    fixture.detectChanges();
    expect(select.disabled).toBe(false);
  });
});
