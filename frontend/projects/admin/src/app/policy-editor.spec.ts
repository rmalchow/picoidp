import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type ClientPolicy, type DefaultPolicy, type PolicyPatch } from './admin-api';
import { PolicyEditor } from './policy-editor';

type Policies = Record<string, DefaultPolicy | ClientPolicy>;

const DEF: DefaultPolicy = { require_mfa: true, require_passkey: null, overridable: ['require_mfa'] };
/** crm follows the default; require_passkey is locked. */
const CRM: ClientPolicy = { require_mfa: null, require_passkey: null, locked: ['require_passkey'], effective: { require_mfa: true, require_passkey: false } };

const client = (id: string, client_id = id, permissions = ['read', 'write']) => ({ id, kind: 'client', name: client_id, client_id, permissions }) as unknown as ClientObj;

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

async function setup(c: ClientObj | null, policies: Policies = { def: DEF, crm: CRM }, editable = true) {
  const api = {
    session: signal(null),
    policy: vi.fn(async (id: string | null) => structuredClone(policies[id ?? 'def'])),
    patchPolicy: vi.fn(async (id: string | null, body: PolicyPatch) => ({ ...structuredClone(policies[id ?? 'def']), ...body })),
  };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(PolicyEditor);
  fixture.componentRef.setInput('client', c);
  fixture.componentRef.setInput('editable', editable);
  await settle(fixture);
  return { fixture, el: fixture.nativeElement as HTMLElement, api };
}

async function settle(fixture: ComponentFixture<unknown>) {
  fixture.detectChanges();
  await fixture.whenStable();
  await new Promise((r) => setTimeout(r)); // the editor's loads and writes are plain promises
  fixture.detectChanges();
}

const button = (el: HTMLElement, text: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.trim() === text);
const rows = (el: HTMLElement) =>
  [...el.querySelectorAll('.row:not(.colhead)')].map((r) => [
    r.querySelector('.lbl')!.textContent!.trim(),
    r.querySelector('.val')!.textContent!.trim(),
    [...r.querySelectorAll('.tag .pill')].map((p) => p.textContent!.trim()).join(' '),
  ]);
const switchOf = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${name}"]`);
async function click(fixture: ComponentFixture<unknown>, el: HTMLElement, name: string) {
  switchOf(el, name)!.click();
  fixture.detectChanges();
}
async function edit(fixture: ComponentFixture<unknown>, el: HTMLElement) {
  button(el, 'Edit')!.click();
  fixture.detectChanges();
}
async function save(fixture: ComponentFixture<unknown>, el: HTMLElement) {
  el.querySelector('form')!.dispatchEvent(new Event('submit'));
  await settle(fixture);
}

describe('PolicyEditor', () => {
  it('keeps one layout in view and edit; built-in tag for an unset default', async () => {
    const { fixture, el } = await setup(null);
    const before = rows(el);
    expect(before).toEqual([
      ['Require MFA', 'On', ''],
      ['Require passkey', 'Off', 'Built-in'],
    ]);
    expect(switchOf(el, 'Clients may override Require MFA')!.checked).toBe(true);
    expect(switchOf(el, 'Clients may override Require passkey')!.checked).toBe(false);
    expect(el.textContent).toContain('My profile is never affected.');
    expect(el.textContent).toContain('requiring one also requires two-step sign-in');
    // Below 40rem the column head is hidden; each toggle then carries the text itself.
    expect(el.querySelectorAll('.act .narrow')).toHaveLength(2);
    await edit(fixture, el);
    expect(rows(el)).toEqual(before);
    expect(switchOf(el, 'Require passkey')!.disabled).toBe(false);
  });

  it('sends only the overridable list, in full, when only it changed', async () => {
    const { fixture, el, api } = await setup(null);
    await edit(fixture, el);
    await click(fixture, el, 'Clients may override Require passkey');
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { overridable: ['require_mfa', 'require_passkey'] });
    expect(button(el, 'Edit')).toBeTruthy();
  });

  it('holds the default\'s PATCH back until a newly required factor is confirmed', async () => {
    const { fixture, el, api } = await setup(null);
    await edit(fixture, el);
    await click(fixture, el, 'Require passkey');
    await save(fixture, el); // submitting does not send
    expect(api.patchPolicy).not.toHaveBeenCalled();
    button(el, 'Save')!.click();
    fixture.detectChanges();
    expect(el.textContent).toContain('This applies to the administration at once. You may have to sign in again.');
    expect(api.patchPolicy).not.toHaveBeenCalled();
    button(el, 'Save')!.click(); // the confirmation's Save
    await settle(fixture);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_passkey: true });
  });

  it('asks nothing when switching a requirement off', async () => {
    const { fixture, el, api } = await setup(null);
    await edit(fixture, el);
    await click(fixture, el, 'Require MFA');
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_mfa: false });
  });

  it('shows a followed field with the effective value, tagged Default; Own starts from it', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    expect(rows(el)[0]).toEqual(['Require MFA', 'On', 'Default']);
    expect(switchOf(el, 'Own require mfa')!.checked).toBe(false);
    await edit(fixture, el);
    await click(fixture, el, 'Own require mfa');
    expect(switchOf(el, 'Require MFA')!.checked).toBe(true);
    expect(rows(el)[0][2]).toBe('');
    await click(fixture, el, 'Require MFA');
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: false });
  });

  it('sends null for a field switched back to the default', async () => {
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: { ...CRM, require_mfa: false, effective: { require_mfa: false, require_passkey: false } } });
    await edit(fixture, el);
    await click(fixture, el, 'Own require mfa');
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null });
  });

  it('shows a locked row without toggles, its kept value, and clears it at once', async () => {
    const crm: ClientPolicy = { require_mfa: false, require_passkey: null, locked: ['require_mfa', 'require_passkey'], effective: { require_mfa: true, require_passkey: false } };
    const { fixture, el, api } = await setup(client('crm'), { def: { ...DEF, overridable: [] }, crm });
    api.patchPolicy.mockResolvedValueOnce({ ...crm, require_mfa: null });
    await edit(fixture, el);
    expect(rows(el)[0][0]).toBe('Require MFA');
    expect(rows(el)[0][1]).toContain('On');
    expect(rows(el)[0][2]).toBe('Locked by the default');
    expect(switchOf(el, 'Own require mfa')).toBeNull();
    expect(switchOf(el, 'Require MFA')).toBeNull();
    expect(el.textContent).toContain("crm's own value Off has no effect");
    el.querySelector<HTMLButtonElement>('button[aria-label="Clear crm\'s own Require MFA"]')!.click();
    await settle(fixture);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null });
    expect(el.textContent).not.toContain('has no effect');
  });

  it('marks MFA as implied by a passkey requirement', async () => {
    const crm: ClientPolicy = { require_mfa: null, require_passkey: true, locked: [], effective: { require_mfa: false, require_passkey: true } };
    const { el } = await setup(client('crm'), { def: { require_mfa: null, require_passkey: null, overridable: ['require_mfa', 'require_passkey'] }, crm });
    expect(rows(el)[0]).toEqual(['Require MFA', 'Off', 'Default Implied by passkey']);
  });

  it('shows a 409 at the field it names', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 409, error: { error: 'locked', message: 'locked by the default', field: 'require_mfa' } }));
    await edit(fixture, el);
    await click(fixture, el, 'Own require mfa');
    await click(fixture, el, 'Require MFA');
    await save(fixture, el);
    expect(el.querySelectorAll('.row:not(.colhead)')[0].querySelector('.kit-field-error')!.textContent).toBe('locked by the default');
    expect(button(el, 'Save')).toBeTruthy();
  });

  it('is read-only without write: no Edit, no Clear', async () => {
    const crm: ClientPolicy = { ...CRM, require_passkey: true };
    const { el } = await setup(client('crm', 'crm', ['read']), { def: DEF, crm }, false);
    expect(button(el, 'Edit')).toBeUndefined();
    expect(switchOf(el, 'Own require mfa')!.disabled).toBe(true);
    expect(switchOf(el, 'Require MFA')!.disabled).toBe(true);
    expect(el.textContent).toContain("crm's own value On has no effect");
    expect(button(el, 'Clear')).toBeUndefined();
  });

  it('resets on another client and drops the late answer for the previous one', async () => {
    const wiki: ClientPolicy = { ...CRM, require_mfa: false, effective: { require_mfa: false, require_passkey: false } };
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: CRM, wiki });
    await edit(fixture, el);
    await click(fixture, el, 'Own require mfa');
    const late = deferred<ClientPolicy>();
    api.policy.mockImplementationOnce(() => late.promise);
    fixture.componentRef.setInput('client', client('crm2', 'crm'));
    fixture.detectChanges();
    fixture.componentRef.setInput('client', client('wiki'));
    await settle(fixture);
    late.resolve({ ...CRM, require_mfa: true });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
    expect(switchOf(el, 'Own require mfa')!.checked).toBe(true);
    expect(rows(el)[0]).toEqual(['Require MFA', 'Off', '']);
  });
});
