import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type ClientPolicy, type DefaultPolicy, type EffectivePolicy, type PolicyPatch } from './admin-api';
import { FolderField } from './folder-field';
import { PolicyEditor } from './policy-editor';

type Policies = Record<string, DefaultPolicy | ClientPolicy>;

/** The passkey uses unset; the sign-up fields unset, nothing named. */
const PK = { passkey_key_uv: null, passkey_key: null, passkey_synced_uv: null, passkey_synced: null };
const SU = { allow_signup: null, require_approval: null, signup_folder_id: null, signup_clients: [], refs: {}, configured: {} };
/** What applies with nothing set anywhere: the built-ins. */
const EFF: EffectivePolicy = {
  require_mfa: false, require_passkey: false,
  passkey_key_uv: 'sign-in', passkey_key: 'second-factor', passkey_synced_uv: 'sign-in', passkey_synced: 'second-factor',
  allow_signup: false, require_approval: false, signup_folder_id: null,
};

const DEF: DefaultPolicy = { ...PK, ...SU, require_mfa: true, require_passkey: null, overridable: ['require_mfa'], effective: { ...EFF, require_mfa: true } };
/** crm follows the default; everything but require_mfa is locked. */
const LOCKED = ['require_passkey', 'passkey_key_uv', 'passkey_key', 'passkey_synced_uv', 'passkey_synced', 'allow_signup', 'require_approval', 'signup_folder_id'] as const;
const CRM: ClientPolicy = {
  ...PK, ...SU, signup_admitted: null, require_mfa: null, require_passkey: null, locked: [...LOCKED],
  effective: { ...EFF, require_mfa: true }, default: { ...EFF, require_mfa: true },
};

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

/** An element's visible text, its pieces joined by spaces (the templates keep no whitespace between tags). */
function text(n: Element | null | undefined): string {
  if (!n) return '';
  const out: string[] = [];
  const walk = (e: Node) => {
    if (e.nodeType === Node.TEXT_NODE) out.push(e.textContent ?? '');
    else if (!(e as Element).classList?.contains('visually-hidden') || e === n) e.childNodes.forEach(walk);
  };
  walk(n);
  return out.join(' ').replace(/\s+/g, ' ').trim();
}
const section = (el: HTMLElement, s: 'strength' | 'signup') => el.querySelector<HTMLElement>(`section[data-section="${s}"]`)!;
const button = (el: HTMLElement, label: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.trim() === label);
/** The rows of the grids: label and what the value column says (outside editing). */
const rows = (el: HTMLElement) =>
  [...el.querySelectorAll('.grid .row:not(.colhead)')].map((r) => [
    text(r.querySelector('.lbl .adm-label')),
    r.querySelector<HTMLInputElement>('.val idp-folder-field input')?.placeholder ?? text(r.querySelector('.val .chip-name') ?? r.querySelector('.val .text')),
  ]);
const row = (el: HTMLElement, field: string) => el.querySelector<HTMLElement>(`[data-field="${field}"]`)!;
/** The passkey table: each row's marked use, or its fixed text. */
const marks = (el: HTMLElement) =>
  [...el.querySelectorAll('table.pk tbody tr')].map((r) => r.querySelector('idp-icon.mark')?.getAttribute('aria-label') ?? text(r.querySelector('td.fixed')));
const switchOf = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${name}"]`);
/** A three-choice row's radio, by the field's label and the choice's text. */
const choice = (el: HTMLElement, field: string, label: string) =>
  [...el.querySelectorAll('fieldset.seg')].filter((f) => text(f.querySelector('legend')) === field)
    .flatMap((f) => [...f.querySelectorAll('label')]).find((l) => text(l) === label)?.querySelector('input') ?? null;
const radio = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[type=radio][aria-label="${name}"]`);
function click(fixture: ComponentFixture<unknown>, input: HTMLInputElement | null) {
  input!.click();
  fixture.detectChanges();
}
function edit(fixture: ComponentFixture<unknown>, el: HTMLElement, s: 'strength' | 'signup' = 'strength') {
  button(section(el, s), 'Edit')!.click();
  fixture.detectChanges();
}
async function save(fixture: ComponentFixture<unknown>, el: HTMLElement, s: 'strength' | 'signup' = 'strength') {
  section(el, s).querySelector('form')!.dispatchEvent(new Event('submit'));
  await settle(fixture);
}

describe('PolicyEditor', () => {
  it('shows the default as text in two sections, no control and no built-in mark outside editing', async () => {
    const { el } = await setup(null);
    expect(text(section(el, 'strength').querySelector('h2'))).toBe('Sign-in strength');
    expect(text(section(el, 'signup').querySelector('h2'))).toBe('Sign-up');
    expect(rows(el)).toEqual([
      ['Require MFA', 'On'],
      ['Require passkey', 'Off'],
      ['Allow sign-up', 'Off'],
      ['Require approval', 'Off'],
      ['Sign-up folder', 'None'],
    ]);
    expect(marks(el)).toEqual(['Sign-in', 'Second factor', 'Sign-in', 'Second factor']);
    expect(el.querySelectorAll('input')).toHaveLength(0);
    expect(el.textContent).not.toContain('Built-in');
    expect(text(row(el, 'require_mfa').querySelector('.ovr'))).toContain('Yes');
    expect(text(row(el, 'require_passkey').querySelector('.ovr'))).toContain('No');
    expect(text(el.querySelector('.colhead'))).toBe('Clients may override');
    expect(text(section(el, 'strength').querySelector('.intro'))).toBe(
      'What applications and the administration demand at sign-in. The passkey table also applies to My profile.');
    expect(text(row(el, 'require_mfa').querySelector('.help'))).toBe('A password alone is not enough.');
  });

  it('edits one section at a time; the other offers no Edit meanwhile', async () => {
    const { fixture, el } = await setup(null);
    edit(fixture, el);
    expect(button(section(el, 'signup'), 'Edit')).toBeUndefined();
    expect(switchOf(el, 'Require passkey')!.disabled).toBe(false);
    expect(switchOf(el, 'Allow sign-up')).toBeNull();
    expect(radio(el, 'Security key, touch only: Second factor')!.checked).toBe(true);
    button(section(el, 'strength'), 'Cancel')!.click();
    fixture.detectChanges();
    expect(button(section(el, 'signup'), 'Edit')).toBeTruthy();
  });

  it('sends only the overridable list, in full, when only it changed', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, switchOf(el, 'Clients may override Require passkey'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { overridable: ['require_mfa', 'require_passkey'] });
    expect(button(section(el, 'strength'), 'Edit')).toBeTruthy();
  });

  it('holds the default\'s PATCH back until a newly required factor is confirmed', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, switchOf(el, 'Require passkey'));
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

  it('asks before a lowered passkey use', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, radio(el, 'Synced passkey, PIN or biometrics: Second factor'));
    await save(fixture, el);
    expect(api.patchPolicy).not.toHaveBeenCalled();
    button(el, 'Save')!.click();
    fixture.detectChanges();
    button(el, 'Save')!.click();
    await settle(fixture);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { passkey_synced_uv: 'second-factor' });
  });

  it('asks nothing before a raised passkey use', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, radio(el, 'Security key, touch only: Sign-in'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { passkey_key: 'sign-in' });
  });

  it('keeps an unset default use unset when its built-in is chosen again', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, radio(el, 'Security key, touch only: Sign-in'));
    click(fixture, radio(el, 'Security key, touch only: Second factor'));
    await save(fixture, el);
    expect(api.patchPolicy).not.toHaveBeenCalled();
  });

  it('asks nothing when switching a requirement off', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, switchOf(el, 'Require MFA'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_mfa: false });
  });

  it('shows a followed field "from default" and a locked one "fixed by default"', async () => {
    const { el } = await setup(client('crm'));
    expect(rows(el)[0]).toEqual(['Require MFA', 'On · from default']);
    expect(rows(el)[1]).toEqual(['Require passkey', 'Off · fixed by default']);
    expect(marks(el)[1]).toBe('Second factor, fixed by default');
    expect(text(section(el, 'strength').querySelector('.intro'))).toBe('What crm demands at sign-in.');
    expect(el.querySelectorAll('input')).toHaveLength(0);
  });

  it('offers Default, On and Off as native radios; Own starts from the choice', async () => {
    const def: DefaultPolicy = { ...DEF, overridable: ['require_mfa', 'require_passkey'] };
    const crm: ClientPolicy = { ...CRM, locked: CRM.locked.filter((f) => f !== 'require_passkey') };
    const { fixture, el, api } = await setup(client('crm'), { def, crm });
    edit(fixture, el);
    const radios = [...el.querySelectorAll<HTMLInputElement>('fieldset.seg input')];
    expect(radios.map((r) => r.type)).toEqual(['radio', 'radio', 'radio', 'radio', 'radio', 'radio']);
    expect(new Set(radios.slice(0, 3).map((r) => r.name)).size).toBe(1);
    expect(radios.some((r) => r.disabled)).toBe(false);
    expect(choice(el, 'Require MFA', 'Default (On)')!.checked).toBe(true);
    click(fixture, choice(el, 'Require passkey', 'On'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_passkey: true });
  });

  it('shows MFA implied at once while a passkey requirement is chosen', async () => {
    const def: DefaultPolicy = { ...DEF, require_mfa: null, effective: EFF, overridable: ['require_mfa', 'require_passkey'] };
    const crm: ClientPolicy = { ...CRM, locked: CRM.locked.filter((f) => f !== 'require_passkey'), effective: EFF, default: EFF };
    const { fixture, el } = await setup(client('crm'), { def, crm });
    edit(fixture, el);
    expect(choice(el, 'Require MFA', 'Default (Off)')).toBeTruthy();
    click(fixture, choice(el, 'Require passkey', 'On'));
    expect(choice(el, 'Require MFA', 'Default (Off)')).toBeNull();
    expect(text(row(el, 'require_mfa').querySelector('.val'))).toBe('On Implied by Require passkey');
    expect(row(el, 'require_mfa').querySelector('idp-icon.lock')).toBeTruthy();
  });

  it('marks MFA as implied by a passkey requirement outside editing', async () => {
    const crm: ClientPolicy = { ...CRM, require_passkey: true, locked: [], effective: { ...EFF, require_passkey: true }, default: EFF };
    const { el } = await setup(client('crm'), { def: { ...DEF, require_mfa: null, effective: EFF }, crm });
    expect(text(row(el, 'require_mfa').querySelector('.val'))).toBe('On Implied by Require passkey');
    expect(rows(el)[1]).toEqual(['Require passkey', 'On']);
  });

  it('sends null for a field switched back to the default', async () => {
    const crm: ClientPolicy = { ...CRM, require_mfa: true, effective: { ...EFF, require_mfa: true }, default: EFF };
    const { fixture, el, api } = await setup(client('crm'), { def: { ...DEF, require_mfa: false, effective: EFF }, crm });
    edit(fixture, el);
    expect(choice(el, 'Require MFA', 'On')!.checked).toBe(true);
    click(fixture, choice(el, 'Require MFA', 'Default (Off)'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null });
  });

  it('chooses a client\'s passkey use, with the default\'s named in a column of its own', async () => {
    const def: DefaultPolicy = { ...DEF, overridable: ['passkey_synced_uv'] };
    const hr: ClientPolicy = { ...CRM, locked: [...LOCKED.filter((f) => f !== 'passkey_synced_uv'), 'require_mfa'] };
    const { fixture, el, api } = await setup(client('hr'), { def, hr });
    expect(text(el.querySelector('table.pk thead'))).toBe('Default Sign-in Second factor Not accepted');
    expect(marks(el)[2]).toBe('Sign-in, from default');
    edit(fixture, el);
    expect(radio(el, 'Synced passkey, PIN or biometrics: Default (Sign-in)')!.checked).toBe(true);
    // A row hr may not override offers no choice.
    expect(radio(el, 'Security key, touch only: Second factor')).toBeNull();
    expect(text(row(el, 'passkey_key').querySelector('td.fixed'))).toBe('Second factor, fixed by default');
    click(fixture, radio(el, 'Synced passkey, PIN or biometrics: Second factor'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith('hr', { passkey_synced_uv: 'second-factor' });
  });

  it('shows a locked row without a control, its kept value, and clears it at once', async () => {
    const crm: ClientPolicy = { ...CRM, require_mfa: false, locked: ['require_mfa', ...LOCKED] };
    const { fixture, el, api } = await setup(client('crm'), { def: { ...DEF, overridable: [] }, crm });
    api.patchPolicy.mockResolvedValueOnce({ ...crm, require_mfa: null });
    edit(fixture, el);
    expect(rows(el)[0]).toEqual(['Require MFA', 'On · fixed by default']);
    expect(choice(el, 'Require MFA', 'On')).toBeNull();
    expect(el.textContent).toContain("crm's own value Off has no effect");
    el.querySelector<HTMLButtonElement>('button[aria-label="Clear crm\'s own Require MFA"]')!.click();
    await settle(fixture);
    expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null });
    expect(el.textContent).not.toContain('has no effect');
  });

  it('shows a locked passkey row\'s kept value', async () => {
    const crm: ClientPolicy = { ...CRM, passkey_key: 'none' };
    const { el } = await setup(client('crm'), { def: DEF, crm });
    expect(text(row(el, 'passkey_key').querySelector('.kept'))).toContain("crm's own value Not accepted has no effect");
  });

  it('shows a 409 at the field it names', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 409, error: { error: 'locked', message: 'locked by the default', field: 'require_mfa' } }));
    edit(fixture, el);
    click(fixture, choice(el, 'Require MFA', 'Off'));
    await save(fixture, el);
    expect(text(row(el, 'require_mfa').querySelector('.kit-field-error'))).toBe('locked by the default');
    expect(button(el, 'Save')).toBeTruthy();
  });

  it('is read-only without write: text, no Edit, no Clear', async () => {
    const crm: ClientPolicy = { ...CRM, require_passkey: true };
    const { el } = await setup(client('crm', 'crm', ['read']), { def: DEF, crm }, false);
    expect(button(el, 'Edit')).toBeUndefined();
    expect(el.querySelectorAll('input')).toHaveLength(0);
    expect(el.textContent).toContain("crm's own value On has no effect");
    expect(button(el, 'Clear')).toBeUndefined();
  });

  it('resets on another client and drops the late answer for the previous one', async () => {
    const wiki: ClientPolicy = { ...CRM, require_mfa: false, effective: { ...EFF, require_mfa: false } };
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: CRM, wiki });
    edit(fixture, el);
    click(fixture, choice(el, 'Require MFA', 'Off'));
    const late = deferred<ClientPolicy>();
    api.policy.mockImplementationOnce(() => late.promise);
    fixture.componentRef.setInput('client', client('crm2', 'crm'));
    fixture.detectChanges();
    fixture.componentRef.setInput('client', client('wiki'));
    await settle(fixture);
    late.resolve({ ...CRM, require_mfa: true });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
    expect(rows(el)[0]).toEqual(['Require MFA', 'Off']);
  });

  describe('sign-up', () => {
    const SIGNUPS = { id: 'f-signups', kind: 'folder' as const, name: 'signups', path: [] };
    const OTHER = { id: 'f-guests', kind: 'folder' as const, name: 'guests', path: [] };
    const WIKI = { id: 'c-wiki', kind: 'client' as const, name: 'wiki' };
    const OPEN_EFF: EffectivePolicy = { ...DEF.effective, allow_signup: true, signup_folder_id: SIGNUPS.id };
    const OPEN: DefaultPolicy = {
      ...DEF, allow_signup: true, signup_folder_id: SIGNUPS.id, overridable: ['require_mfa', 'allow_signup', 'signup_folder_id'],
      refs: { [SIGNUPS.id]: SIGNUPS }, signup_clients: [WIKI], effective: OPEN_EFF,
    };
    const CRM_OPEN: ClientPolicy = {
      ...CRM, locked: CRM.locked.filter((f) => f !== 'allow_signup' && f !== 'signup_folder_id'),
      refs: { [SIGNUPS.id]: SIGNUPS }, effective: OPEN_EFF, default: OPEN_EFF,
    };
    const pick = (fixture: ComponentFixture<unknown>, o: object) => {
      fixture.debugElement.query(By.directive(FolderField)).componentInstance.picked.emit(o);
      fixture.detectChanges();
    };

    it('shows the folder as a chip and the clients admitting its users, in the Sign-up section', async () => {
      const { el } = await setup(null, { def: OPEN });
      expect(rows(el).slice(2)).toEqual([
        ['Allow sign-up', 'On'],
        ['Require approval', 'Off'],
        ['Sign-up folder', 'signups'],
      ]);
      const su = section(el, 'signup');
      expect(text(su.querySelector('.signup-clients'))).toBe('Users who sign up can sign in to: wiki');
      expect(text(su.querySelector('.intro'))).toBe('Whether people can create their own account, and where it is created.');
      expect(section(el, 'strength').querySelector('.signup-clients')).toBeNull();
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
    });

    it('warns when sign-up is on without an existing folder; a deleted one is named so', async () => {
      const { el } = await setup(null, { def: { ...OPEN, refs: {}, signup_clients: [] } });
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'Folder deleted']);
      expect(text(section(el, 'signup').querySelector('.kit-msg.warn'))).toBe('Sign-up is on, but there is no sign-up folder: nobody can sign up.');
      expect(el.querySelector('.signup-clients')).toBeNull();
    });

    it('switches sign-up on without asking, and sends a picked folder by id', async () => {
      const { fixture, el, api } = await setup(null);
      edit(fixture, el, 'signup');
      expect(button(section(el, 'strength'), 'Edit')).toBeUndefined();
      click(fixture, switchOf(el, 'Allow sign-up'));
      pick(fixture, OTHER);
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { allow_signup: true, signup_folder_id: OTHER.id });
    });

    it('clears the default\'s folder to none', async () => {
      const { fixture, el, api } = await setup(null, { def: OPEN });
      edit(fixture, el, 'signup');
      el.querySelector<HTMLButtonElement>('idp-folder-field button[aria-label="Clear Sign-up folder"]')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('idp-folder-field input')!.placeholder).toBe('No folder selected');
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { signup_folder_id: null });
    });

    it('warns on a client whose Who may sign in does not admit the folder', async () => {
      const crm: ClientPolicy = { ...CRM_OPEN, signup_admitted: false, signup_clients: [WIKI] };
      const { el } = await setup(client('crm'), { def: OPEN, crm });
      expect(text(row(el, 'signup_folder_id').querySelector('.val'))).toBe('signups · from default');
      expect(text(section(el, 'signup').querySelector('.kit-msg.warn'))).toBe(
        'signups is not admitted under Who may sign in: users who sign up cannot sign in to crm until it or a folder above it is listed.',
      );
    });

    it('starts a client\'s own folder from the default\'s, and sends the one picked', async () => {
      const { fixture, el, api } = await setup(client('crm'), { def: OPEN, crm: CRM_OPEN });
      edit(fixture, el, 'signup');
      expect(el.querySelector('idp-folder-field')).toBeNull();
      expect(choice(el, 'Sign-up folder', 'Default (signups)')!.checked).toBe(true);
      click(fixture, choice(el, 'Sign-up folder', 'Own'));
      expect(el.querySelector('idp-folder-field')).toBeTruthy();
      pick(fixture, OTHER);
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { signup_folder_id: OTHER.id });
    });

    it('hides the clients notice while sign-up is off or no client admits the folder', async () => {
      const { el } = await setup(null, { def: { ...OPEN, allow_signup: false, effective: { ...OPEN_EFF, allow_signup: false } } });
      expect(el.querySelector('.signup-clients')).toBeNull();
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
      TestBed.resetTestingModule();
      const again = await setup(null, { def: { ...OPEN, signup_clients: [] } });
      expect(again.el.querySelector('.signup-clients')).toBeNull();
    });

    it('sends null for a client\'s own folder switched back to the default', async () => {
      const crm: ClientPolicy = {
        ...CRM_OPEN, signup_folder_id: OTHER.id, refs: { [OTHER.id]: OTHER, [SIGNUPS.id]: SIGNUPS },
        effective: { ...OPEN_EFF, signup_folder_id: OTHER.id },
      };
      const { fixture, el, api } = await setup(client('crm'), { def: OPEN, crm });
      expect(rows(el)[4]).toEqual(['Sign-up folder', 'guests']);
      edit(fixture, el, 'signup');
      click(fixture, choice(el, 'Sign-up folder', 'Default (signups)'));
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { signup_folder_id: null });
    });

    it('shows a locked sign-up folder without a choice or picker, and its kept value by name', async () => {
      const crm: ClientPolicy = {
        ...CRM_OPEN, signup_folder_id: OTHER.id, locked: [...CRM_OPEN.locked, 'signup_folder_id'], refs: { [OTHER.id]: OTHER, [SIGNUPS.id]: SIGNUPS },
      };
      const { fixture, el } = await setup(client('crm'), { def: OPEN, crm });
      edit(fixture, el, 'signup');
      expect(text(row(el, 'signup_folder_id').querySelector('.val'))).toBe('signups · fixed by default');
      expect(choice(el, 'Sign-up folder', 'Own')).toBeNull();
      expect(el.querySelector('idp-folder-field')).toBeNull();
      expect(el.textContent).toContain("crm's own value guests has no effect");
    });

    it('hides the admission warning when the folder is admitted', async () => {
      const crm: ClientPolicy = { ...CRM_OPEN, signup_admitted: true, signup_clients: [WIKI] };
      const { el } = await setup(client('crm'), { def: OPEN, crm });
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
    });
  });

  describe('configured fields', () => {
    it('shows a configured default field locked with its variable, never sends it, and keeps it locked after a save', async () => {
      const def: DefaultPolicy = { ...DEF, configured: { require_mfa: 'IDP_SETTING_REQUIRE_MFA' } };
      const { fixture, el, api } = await setup(null, { def });
      expect(rows(el)[0]).toEqual(['Require MFA', 'On Set by configuration (IDP_SETTING_REQUIRE_MFA)']);
      edit(fixture, el);
      expect(switchOf(el, 'Require MFA')).toBeNull();
      click(fixture, radio(el, 'Security key, touch only: Sign-in'));
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { passkey_key: 'sign-in' });
      expect(rows(el)[0]).toEqual(['Require MFA', 'On Set by configuration (IDP_SETTING_REQUIRE_MFA)']);
      edit(fixture, el);
      expect(switchOf(el, 'Require MFA')).toBeNull();
    });

    it('shows a configured passkey use fixed, without a choice', async () => {
      const def: DefaultPolicy = { ...DEF, passkey_synced: 'none', effective: { ...DEF.effective, passkey_synced: 'none' }, configured: { passkey_synced: 'IDP_SETTING_PASSKEY_SYNCED' } };
      const { fixture, el } = await setup(null, { def });
      edit(fixture, el);
      expect(radio(el, 'Synced passkey, no verification: Sign-in')).toBeNull();
      expect(text(row(el, 'passkey_synced').querySelector('td.fixed'))).toBe('Not accepted Set by configuration (IDP_SETTING_PASSKEY_SYNCED)');
    });

    it('fixes every "Clients may override" toggle under a configured overridable list, tagged once', async () => {
      const def: DefaultPolicy = { ...DEF, configured: { overridable: 'IDP_SETTINGS_FILE' } };
      const { fixture, el, api } = await setup(null, { def });
      const strength = section(el, 'strength');
      expect(strength.querySelectorAll('.colhead .pill')).toHaveLength(1);
      expect(text(strength.querySelector('.colhead'))).toContain('Set by the settings file');
      edit(fixture, el);
      expect(el.querySelectorAll('input[role=switch][aria-label^="Clients may override"]')).toHaveLength(0);
      click(fixture, switchOf(el, 'Require passkey'));
      button(el, 'Save')!.click(); // the confirmation's question
      fixture.detectChanges();
      button(el, 'Save')!.click();
      await settle(fixture);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_passkey: true });
    });

    it('shows a client row locked by the default and configured: its kept value tagged, without Clear', async () => {
      const crm: ClientPolicy = { ...CRM, allow_signup: true, configured: { allow_signup: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(client('crm'), { def: DEF, crm });
      edit(fixture, el, 'signup');
      const kept = row(el, 'allow_signup').querySelector('.kept')!;
      expect(kept.textContent).toContain("crm's own value On has no effect");
      expect(kept.textContent).toContain('Set by the settings file');
      expect(button(el, 'Clear')).toBeUndefined();
    });

    it('shows a configured client field without its choices, and the configured folder without a picker', async () => {
      const def: DefaultPolicy = { ...DEF, overridable: ['require_mfa', 'signup_folder_id'] };
      const crm: ClientPolicy = { ...CRM, require_mfa: false, effective: { ...CRM.effective, require_mfa: false },
        configured: { require_mfa: 'IDP_SETTINGS_FILE', signup_folder_id: 'IDP_SETTINGS_FILE' }, locked: LOCKED.filter((f) => f !== 'signup_folder_id') };
      const { fixture, el, api } = await setup(client('crm'), { def, crm });
      edit(fixture, el);
      expect(rows(el)[0]).toEqual(['Require MFA', 'Off Set by the settings file']);
      expect(choice(el, 'Require MFA', 'On')).toBeNull();
      await save(fixture, el);
      expect(api.patchPolicy).not.toHaveBeenCalled();
      edit(fixture, el, 'signup');
      expect(choice(el, 'Sign-up folder', 'Own')).toBeNull();
      expect(el.querySelector('idp-folder-field')).toBeNull();
    });

    it('shows a 409 configured at the field', async () => {
      const { fixture, el, api } = await setup(null);
      api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 409, error: { error: 'configured', message: 'set by configuration', field: 'require_mfa' } }));
      edit(fixture, el);
      click(fixture, switchOf(el, 'Require MFA'));
      await save(fixture, el);
      expect(text(row(el, 'require_mfa').querySelector('.kit-field-error'))).toBe('set by configuration');
    });

    it('offers no Edit in a section whose fields are all configured', async () => {
      const signup = { allow_signup: 'f', require_approval: 'f', signup_folder_id: 'f' };
      const { el } = await setup(null, { def: { ...DEF, configured: { ...signup, overridable: 'IDP_SETTINGS_FILE' } } });
      expect(button(section(el, 'signup'), 'Edit')).toBeUndefined();
      expect(button(section(el, 'strength'), 'Edit')).toBeTruthy();
      TestBed.resetTestingModule();
      const crm = await setup(client('crm'), { def: DEF, crm: { ...CRM, configured: signup } });
      expect(button(section(crm.el, 'signup'), 'Edit')).toBeUndefined();
      TestBed.resetTestingModule();
      const partial = await setup(null, { def: { ...DEF, configured: signup } });
      expect(button(section(partial.el, 'signup'), 'Edit')).toBeTruthy();
    });
  });
});
