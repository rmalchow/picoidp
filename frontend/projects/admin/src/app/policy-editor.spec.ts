import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type ClientPolicy, type DefaultPolicy, type PolicyPatch } from './admin-api';
import { FolderField } from './folder-field';
import { PolicyEditor } from './policy-editor';

type Policies = Record<string, DefaultPolicy | ClientPolicy>;

/** The sign-up fields unset, nothing named; and their effective values with nothing set anywhere. */
const SU = { allow_signup: null, require_approval: null, signup_folder_id: null, signup_clients: [], refs: {}, configured: {} };
const EFF = { allow_signup: false, require_approval: false, signup_folder_id: null };

const DEF: DefaultPolicy = { ...SU, require_mfa: true, require_passkey: null, overridable: ['require_mfa'] };
/** crm follows the default; require_passkey is locked. */
const CRM: ClientPolicy = { ...SU, signup_admitted: null, require_mfa: null, require_passkey: null, locked: ['require_passkey'], effective: { ...EFF, require_mfa: true, require_passkey: false } };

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
    // The folder row: what it shows, the chip by its name.
    // While editing it is the folder field: its chip, or its empty search's placeholder.
    r.querySelector<HTMLInputElement>('.val idp-folder-field input')?.placeholder ??
      (r.querySelector('.val .chip-name') ?? r.querySelector('.val .cur') ?? r.querySelector('.val'))!.textContent!.trim(),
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
      ['Allow sign-up', 'Off', 'Built-in'],
      ['Require approval', 'Off', 'Built-in'],
      ['Sign-up folder', 'None', 'Built-in'],
    ]);
    expect(switchOf(el, 'Clients may override Require MFA')!.checked).toBe(true);
    expect(switchOf(el, 'Clients may override Require passkey')!.checked).toBe(false);
    expect(el.textContent).toContain('My profile is never affected.');
    expect(el.textContent).toContain('requiring one also requires two-step sign-in');
    // Below 40rem the column head is hidden; each toggle then carries the text itself.
    expect(el.querySelectorAll('.act .narrow')).toHaveLength(5);
    await edit(fixture, el);
    // Same rows; the folder becomes its field, empty: "No folder selected".
    expect(rows(el)).toEqual([...before.slice(0, 4), ['Sign-up folder', 'No folder selected', 'Built-in']]);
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
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: { ...CRM, require_mfa: false, effective: { ...EFF, require_mfa: false, require_passkey: false } } });
    await edit(fixture, el);
    await click(fixture, el, 'Own require mfa');
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null });
  });

  it('shows a locked row without toggles, its kept value, and clears it at once', async () => {
    const crm: ClientPolicy = { ...SU, signup_admitted: null, require_mfa: false, require_passkey: null, locked: ['require_mfa', 'require_passkey'], effective: { ...EFF, require_mfa: true, require_passkey: false } };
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
    const crm: ClientPolicy = { ...SU, signup_admitted: null, require_mfa: null, require_passkey: true, locked: [], effective: { ...EFF, require_mfa: false, require_passkey: true } };
    const { el } = await setup(client('crm'), { def: { ...SU, require_mfa: null, require_passkey: null, overridable: ['require_mfa', 'require_passkey'] }, crm });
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
    const wiki: ClientPolicy = { ...CRM, require_mfa: false, effective: { ...EFF, require_mfa: false, require_passkey: false } };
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

  describe('sign-up', () => {
    const SIGNUPS = { id: 'f-signups', kind: 'folder' as const, name: 'signups', path: [] };
    const OTHER = { id: 'f-guests', kind: 'folder' as const, name: 'guests', path: [] };
    const WIKI = { id: 'c-wiki', kind: 'client' as const, name: 'wiki' };
    const OPEN: DefaultPolicy = {
      ...DEF, allow_signup: true, signup_folder_id: SIGNUPS.id, overridable: ['require_mfa', 'allow_signup', 'signup_folder_id'],
      refs: { [SIGNUPS.id]: SIGNUPS }, signup_clients: [WIKI],
    };
    const pick = (fixture: ComponentFixture<unknown>, o: object) => {
      fixture.debugElement.query(By.directive(FolderField)).componentInstance.picked.emit(o);
      fixture.detectChanges();
    };

    it('shows the folder as a chip and the clients admitting its users', async () => {
      const { el } = await setup(null, { def: OPEN });
      expect(rows(el).slice(2)).toEqual([
        ['Allow sign-up', 'On', ''],
        ['Require approval', 'Off', 'Built-in'],
        ['Sign-up folder', 'signups', ''],
      ]);
      expect(el.querySelector('.signup-clients')!.textContent).toContain('Users who sign up can sign in to:');
      expect(el.querySelector('.signup-clients')!.textContent).toContain('wiki');
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
    });

    it('warns when sign-up is on without an existing folder; a deleted one is named so', async () => {
      const { el } = await setup(null, { def: { ...OPEN, refs: {}, signup_clients: [] } });
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'Folder deleted', '']);
      expect(el.querySelector('.kit-msg.warn')!.textContent).toBe('Sign-up is on, but there is no sign-up folder: nobody can sign up.');
      expect(el.querySelector('.signup-clients')).toBeNull();
    });

    it('switches sign-up on without asking, and sends a picked folder by id', async () => {
      const { fixture, el, api } = await setup(null);
      await edit(fixture, el);
      await click(fixture, el, 'Allow sign-up');
      pick(fixture, OTHER);
      expect(rows(el)[4][1]).toContain('guests');
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { allow_signup: true, signup_folder_id: OTHER.id });
    });

    it('clears the default\'s folder to none', async () => {
      const { fixture, el, api } = await setup(null, { def: OPEN });
      await edit(fixture, el);
      el.querySelector<HTMLButtonElement>('idp-folder-field button[aria-label="Clear Sign-up folder"]')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('idp-folder-field input')!.placeholder).toBe('No folder selected');
      expect(rows(el)[4][2]).toBe('Built-in');
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { signup_folder_id: null });
    });

    it('warns on a client whose Who may sign in does not admit the folder', async () => {
      const crm: ClientPolicy = {
        ...CRM, signup_admitted: false, refs: { [SIGNUPS.id]: SIGNUPS }, signup_clients: [WIKI],
        effective: { ...CRM.effective, allow_signup: true, signup_folder_id: SIGNUPS.id },
      };
      const { el } = await setup(client('crm'), { def: OPEN, crm });
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'signups', 'Default']);
      expect(el.querySelector('.kit-msg.warn')!.textContent).toBe(
        'signups is not admitted under Who may sign in: users who sign up cannot sign in to crm until it or a folder above it is listed.',
      );
    });

    it('starts a client\'s own folder from the effective one, and sends the one picked', async () => {
      const crm: ClientPolicy = { ...CRM, refs: { [SIGNUPS.id]: SIGNUPS }, effective: { ...CRM.effective, signup_folder_id: SIGNUPS.id } };
      const { fixture, el, api } = await setup(client('crm'), { def: OPEN, crm });
      await edit(fixture, el);
      expect(el.querySelector('idp-picker')).toBeNull();
      await click(fixture, el, 'Own sign-up folder');
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'signups', '']);
      pick(fixture, OTHER);
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { signup_folder_id: OTHER.id });
    });

    it('hides the clients notice while sign-up is off or no client admits the folder', async () => {
      const { el } = await setup(null, { def: { ...OPEN, allow_signup: false } });
      expect(el.querySelector('.signup-clients')).toBeNull();
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
      TestBed.resetTestingModule();
      const again = await setup(null, { def: { ...OPEN, signup_clients: [] } });
      expect(again.el.querySelector('.signup-clients')).toBeNull();
    });

    it('sends null for a client\'s own folder switched back to the default', async () => {
      const crm: ClientPolicy = {
        ...CRM, signup_folder_id: OTHER.id, refs: { [OTHER.id]: OTHER, [SIGNUPS.id]: SIGNUPS },
        effective: { ...CRM.effective, signup_folder_id: OTHER.id },
      };
      const { fixture, el, api } = await setup(client('crm'), { def: OPEN, crm });
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'guests', '']);
      await edit(fixture, el);
      await click(fixture, el, 'Own sign-up folder');
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { signup_folder_id: null });
    });

    it('shows a locked sign-up folder without a toggle or picker, and its kept value by name', async () => {
      const crm: ClientPolicy = {
        ...CRM, signup_folder_id: OTHER.id, locked: ['require_passkey', 'signup_folder_id'], refs: { [OTHER.id]: OTHER, [SIGNUPS.id]: SIGNUPS },
        effective: { ...CRM.effective, signup_folder_id: SIGNUPS.id },
      };
      const { fixture, el } = await setup(client('crm'), { def: OPEN, crm });
      await edit(fixture, el);
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'signups', 'Locked by the default']);
      expect(switchOf(el, 'Own sign-up folder')).toBeNull();
      expect(el.querySelector('idp-picker')).toBeNull();
      expect(el.textContent).toContain("crm's own value guests has no effect");
    });

    it('hides the admission warning when the folder is admitted', async () => {
      const crm: ClientPolicy = {
        ...CRM, signup_admitted: true, refs: { [SIGNUPS.id]: SIGNUPS }, signup_clients: [WIKI],
        effective: { ...CRM.effective, allow_signup: true, signup_folder_id: SIGNUPS.id },
      };
      const { el } = await setup(client('crm'), { def: OPEN, crm });
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
    });
  });

  describe('configured fields', () => {
    it('shows a configured default field locked with its variable, never sends it, and keeps it locked after a save', async () => {
      const def: DefaultPolicy = { ...DEF, configured: { require_mfa: 'IDP_SETTING_REQUIRE_MFA' } };
      const { fixture, el, api } = await setup(null, { def });
      expect(rows(el)[0]).toEqual(['Require MFA', 'On', 'Set by configuration (IDP_SETTING_REQUIRE_MFA)']);
      await edit(fixture, el);
      expect(switchOf(el, 'Require MFA')).toBeNull();
      await click(fixture, el, 'Require approval');
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_approval: true });
      expect(rows(el)[0]).toEqual(['Require MFA', 'On', 'Set by configuration (IDP_SETTING_REQUIRE_MFA)']);
      await edit(fixture, el);
      expect(switchOf(el, 'Require MFA')).toBeNull();
    });

    it('fixes every "Clients may override" toggle under a configured overridable list, tagged once', async () => {
      const def: DefaultPolicy = { ...DEF, configured: { overridable: 'IDP_SETTINGS_FILE' } };
      const { fixture, el, api } = await setup(null, { def });
      expect(el.querySelectorAll('.colhead .pill')).toHaveLength(1);
      expect(el.querySelector('.colhead')!.textContent).toContain('Set by the settings file');
      await edit(fixture, el);
      for (const f of ['Require MFA', 'Require passkey', 'Allow sign-up', 'Require approval', 'Sign-up folder']) {
        expect(switchOf(el, 'Clients may override ' + f)!.disabled).toBe(true);
      }
      await click(fixture, el, 'Require passkey');
      button(el, 'Save')!.click(); // the confirmation's question
      fixture.detectChanges();
      button(el, 'Save')!.click();
      await settle(fixture);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_passkey: true });
    });

    it('shows a client row locked by the default and configured: its kept value tagged, without Clear', async () => {
      const crm: ClientPolicy = { ...CRM, require_passkey: true, configured: { require_passkey: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(client('crm'), { def: DEF, crm });
      await edit(fixture, el);
      expect(rows(el)[1]).toEqual(['Require passkey', 'Off', 'Locked by the default']);
      const kept = el.querySelector('.kept')!;
      expect(kept.textContent).toContain("crm's own value On has no effect");
      expect(kept.textContent).toContain('Set by the settings file');
      expect(button(el, 'Clear')).toBeUndefined();
    });

    it('shows a configured client field without its toggles, and the configured folder without a picker', async () => {
      const def: DefaultPolicy = { ...DEF, overridable: ['require_mfa', 'signup_folder_id'] };
      const crm: ClientPolicy = { ...CRM, require_mfa: false, effective: { ...CRM.effective, require_mfa: false },
        configured: { require_mfa: 'IDP_SETTINGS_FILE', signup_folder_id: 'IDP_SETTINGS_FILE' }, locked: ['require_passkey', 'allow_signup', 'require_approval'] };
      const { fixture, el, api } = await setup(client('crm'), { def, crm });
      await edit(fixture, el);
      expect(rows(el)[0]).toEqual(['Require MFA', 'Off', 'Set by the settings file']);
      expect(switchOf(el, 'Own require mfa')).toBeNull();
      expect(switchOf(el, 'Require MFA')).toBeNull();
      expect(switchOf(el, 'Own sign-up folder')).toBeNull();
      expect(el.querySelector('idp-picker')).toBeNull();
      await save(fixture, el);
      expect(api.patchPolicy).not.toHaveBeenCalled();
    });

    it('shows a 409 configured at the field', async () => {
      const { fixture, el, api } = await setup(null);
      api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 409, error: { error: 'configured', message: 'set by configuration', field: 'require_mfa' } }));
      await edit(fixture, el);
      await click(fixture, el, 'Require MFA');
      await save(fixture, el);
      expect(el.querySelectorAll('.row:not(.colhead)')[0].querySelector('.kit-field-error')!.textContent).toBe('set by configuration');
    });

    it('offers no Edit when every field is configured', async () => {
      const all = { require_mfa: 'f', require_passkey: 'f', allow_signup: 'f', require_approval: 'f', signup_folder_id: 'f' };
      const { el } = await setup(null, { def: { ...DEF, configured: { ...all, overridable: 'IDP_SETTINGS_FILE' } } });
      expect(button(el, 'Edit')).toBeUndefined();
      TestBed.resetTestingModule();
      const crm = await setup(client('crm'), { def: DEF, crm: { ...CRM, configured: all } });
      expect(button(crm.el, 'Edit')).toBeUndefined();
      TestBed.resetTestingModule();
      const partial = await setup(null, { def: { ...DEF, configured: all } });
      expect(button(partial.el, 'Edit')).toBeTruthy();
    });
  });
});
