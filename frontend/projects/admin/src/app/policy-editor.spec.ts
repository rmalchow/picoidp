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
const row = (el: HTMLElement, field: string) => el.querySelector<HTMLElement>(`[data-field="${field}"]`)!;
/** A kit toggle by its accessible name. */
const toggle = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${name}"]`);
/** A client's own boolean (four states), by the field's label; its name carries the state. */
const own = (el: HTMLElement, name: string) => el.querySelector<HTMLButtonElement>(`idp-policy-switch button[aria-label^="${name}: "]`);
/** A bar's step (or "Use default"), by the bar's name and the step's. */
const step = (el: HTMLElement, bar: string, name: string) =>
  el.querySelector<HTMLInputElement>(`[role=radiogroup][aria-label="${bar}"] input[aria-label="${name}"]`);
const bar = (el: HTMLElement, name: string) => el.querySelector<HTMLElement>(`[role=radiogroup][aria-label="${name}"]`);
function click(fixture: ComponentFixture<unknown>, input: HTMLElement | null) {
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
/** Every control of the bands, as what a mode switch must not move: its kind and name. */
const controls = (el: HTMLElement) =>
  [...el.querySelectorAll<HTMLElement>('.ctl input, .ctl idp-policy-switch button')].map((c) => `${c.tagName}:${c.getAttribute('aria-label')}`);

describe('PolicyEditor', () => {
  it('draws the same controls in reading and editing, disabled while reading, one section edited at a time', async () => {
    const { fixture, el } = await setup(null);
    expect(text(section(el, 'strength').querySelector('h2'))).toBe('Sign-in strength');
    expect(text(section(el, 'signup').querySelector('h2'))).toBe('Sign-up');
    expect(text(section(el, 'strength').querySelector('.colhead'))).toBe('Password TOTP Passkey Clients may override');
    const before = controls(el);
    expect(before.length).toBeGreaterThan(0);
    expect([...el.querySelectorAll<HTMLInputElement>('.ctl input')].every((i) => i.disabled)).toBe(true);
    expect(toggle(el, 'Allow sign-up')!.checked).toBe(false);
    expect(bar(el, 'Required sign-in')!.dataset['value']).toBe('mfa');
    expect(step(el, 'Security key, touch only', 'Second factor')!.checked).toBe(true);
    edit(fixture, el);
    expect(controls(el)).toEqual(before);
    expect(step(el, 'Required sign-in', 'Passkey')!.disabled).toBe(false);
    expect(toggle(el, 'Allow sign-up')!.disabled).toBe(true); // the other section
    expect(button(section(el, 'signup'), 'Edit')).toBeUndefined();
    button(section(el, 'strength'), 'Cancel')!.click();
    fixture.detectChanges();
    expect(button(section(el, 'signup'), 'Edit')).toBeTruthy();
  });

  it('sets both requirements from the Required sign-in bar, after confirming a raise', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, step(el, 'Required sign-in', 'Passkey'));
    await save(fixture, el); // submitting does not send
    expect(api.patchPolicy).not.toHaveBeenCalled();
    button(el, 'Save')!.click();
    fixture.detectChanges();
    expect(el.textContent).toContain('This applies to the administration at once. You may have to sign in again.');
    button(el, 'Save')!.click(); // the confirmation's Save
    await settle(fixture);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_passkey: true });
  });

  it('lowers Required sign-in to Password without asking; an unset field stays unset', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, step(el, 'Required sign-in', 'Password'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { require_mfa: false });
  });

  it('lets clients override Required sign-in as both fields', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, toggle(el, 'Clients may override Required sign-in'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { overridable: ['require_mfa', 'require_passkey'] });
  });

  it('asks before a lowered passkey use; the built-in chosen again sends nothing', async () => {
    const { fixture, el, api } = await setup(null);
    edit(fixture, el);
    click(fixture, step(el, 'Security key, touch only', 'Sign-in'));
    click(fixture, step(el, 'Security key, touch only', 'Second factor'));
    click(fixture, step(el, 'Synced passkey, PIN or biometrics', 'Second factor'));
    await save(fixture, el);
    expect(api.patchPolicy).not.toHaveBeenCalled();
    button(el, 'Save')!.click();
    fixture.detectChanges();
    button(el, 'Save')!.click();
    await settle(fixture);
    expect(api.patchPolicy).toHaveBeenCalledWith(null, { passkey_synced_uv: 'second-factor' });
  });

  describe('passkey without PIN at Sign-in under two-step sign-in (passkey-signin-mfa)', () => {
    const warn = (el: HTMLElement) => text(el.querySelector('[data-warn="one-factor-sign-in"]'));

    it('warns on the default page, live while editing', async () => {
      const { fixture, el } = await setup(null);
      expect(warn(el)).toBe(''); // touch-only kinds at their built-in Second factor
      edit(fixture, el);
      click(fixture, step(el, 'Security key, touch only', 'Sign-in'));
      expect(warn(el)).toMatch(/^Security key, touch only at Sign-in: such a passkey alone can't meet two-step sign-in/);
      click(fixture, step(el, 'Required sign-in', 'Password'));
      expect(warn(el)).toBe('');
    });

    const def: DefaultPolicy = { ...DEF, passkey_synced: 'sign-in', overridable: ['require_mfa', 'require_passkey'],
      effective: { ...DEF.effective, passkey_synced: 'sign-in' } };
    const dflt: EffectivePolicy = { ...EFF, require_mfa: true, passkey_synced: 'sign-in' };
    const crm: ClientPolicy = { ...CRM, locked: LOCKED.filter((f) => f !== 'require_passkey'), effective: dflt, default: dflt };

    it('warns on a client by the values it inherits, in reading too', async () => {
      const { el } = await setup(client('crm'), { def, crm });
      expect(warn(el)).toMatch(/^Synced passkey, no verification at Sign-in: /);
    });

    it('does not warn on a client whose own Required sign-in is Password', async () => {
      const off: ClientPolicy = { ...crm, require_mfa: false, require_passkey: false, effective: { ...dflt, require_mfa: false } };
      const { el } = await setup(client('crm'), { def, crm: off });
      expect(warn(el)).toBe('');
    });
  });

  describe('a client', () => {
    const def: DefaultPolicy = { ...DEF, overridable: ['require_mfa', 'require_passkey', 'passkey_synced_uv', 'allow_signup'] };
    const crm: ClientPolicy = { ...CRM, locked: LOCKED.filter((f) => !def.overridable.includes(f)) };

    it('shows the default beside its own value, following the default until set', async () => {
      const { el } = await setup(client('crm'), { def, crm });
      expect(text(section(el, 'strength').querySelector('.colhead'))).toBe('Default Password TOTP Passkey This client Password TOTP Passkey');
      expect(bar(el, 'Required sign-in, default')!.dataset['value']).toBe('mfa');
      expect(bar(el, 'Required sign-in')!.dataset['value']).toBe('default');
      expect(toggle(el, 'Allow sign-up, default')!.disabled).toBe(true);
      expect(own(el, 'Allow sign-up')!.getAttribute('aria-label')).toBe('Allow sign-up: follows default');
      expect(own(el, 'Allow sign-up')!.disabled).toBe(true);
      expect(own(el, 'Require approval')!.getAttribute('aria-label')).toBe('Require approval: locked to default');
      expect(bar(el, 'Security key, touch only: locked to default')).toBeTruthy();
      expect(text(section(el, 'strength').querySelector('.expl'))).toMatch(/^What crm demands at sign-in\. /);
    });

    it('cycles a boolean follows default, off, on, and saves the own value', async () => {
      const { fixture, el, api } = await setup(client('crm'), { def, crm });
      edit(fixture, el, 'signup');
      expect(own(el, 'Require approval')!.disabled).toBe(true); // locked
      click(fixture, own(el, 'Allow sign-up'));
      expect(own(el, 'Allow sign-up')!.getAttribute('aria-label')).toBe('Allow sign-up: off');
      click(fixture, own(el, 'Allow sign-up'));
      expect(own(el, 'Allow sign-up')!.getAttribute('aria-label')).toBe('Allow sign-up: on');
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { allow_signup: true });
    });

    it('sends null for a boolean cycled back to the default', async () => {
      const mine: ClientPolicy = { ...crm, allow_signup: true };
      const { fixture, el, api } = await setup(client('crm'), { def, crm: mine });
      edit(fixture, el, 'signup');
      click(fixture, own(el, 'Allow sign-up'));
      expect(own(el, 'Allow sign-up')!.getAttribute('aria-label')).toBe('Allow sign-up: follows default');
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { allow_signup: null });
    });

    it('sets both requirements for an own Required sign-in, and clears both for the default', async () => {
      const { fixture, el, api } = await setup(client('crm'), { def, crm });
      edit(fixture, el);
      expect(step(el, 'Required sign-in', 'Use default')!.checked).toBe(true);
      click(fixture, step(el, 'Required sign-in', 'TOTP'));
      click(fixture, step(el, 'Synced passkey, PIN or biometrics', 'Second factor'));
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: true, require_passkey: false, passkey_synced_uv: 'second-factor' });
      TestBed.resetTestingModule();
      const set: ClientPolicy = { ...crm, require_mfa: true, require_passkey: true };
      const again = await setup(client('crm'), { def, crm: set });
      expect(bar(again.el, 'Required sign-in')!.dataset['value']).toBe('passkey');
      edit(again.fixture, again.el);
      click(again.fixture, step(again.el, 'Required sign-in', 'Use default'));
      await save(again.fixture, again.el);
      expect(again.api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null, require_passkey: null });
    });

    it('shows a locked row with a lock, its kept value, and clears it at once', async () => {
      const kept: ClientPolicy = { ...CRM, require_mfa: false, locked: ['require_mfa', ...LOCKED] };
      const { fixture, el, api } = await setup(client('crm'), { def: { ...DEF, overridable: [] }, crm: kept });
      api.patchPolicy.mockResolvedValueOnce({ ...kept, require_mfa: null });
      edit(fixture, el);
      expect(bar(el, 'Required sign-in: locked to default')!.querySelector('idp-icon.lock')).toBeTruthy();
      expect(step(el, 'Required sign-in: locked to default', 'Passkey')!.disabled).toBe(true);
      expect(text(row(el, 'level').querySelector('.kept'))).toContain("crm's own value Password has no effect");
      el.querySelector<HTMLButtonElement>('button[aria-label="Clear crm\'s own Required sign-in"]')!.click();
      await settle(fixture);
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { require_mfa: null });
      expect(el.textContent).not.toContain('has no effect');
    });

    it('shows a 409 at the field it names', async () => {
      const { fixture, el, api } = await setup(client('crm'), { def, crm });
      api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 409, error: { error: 'locked', message: 'locked by the default', field: 'allow_signup' } }));
      edit(fixture, el, 'signup');
      click(fixture, own(el, 'Allow sign-up'));
      await save(fixture, el, 'signup');
      expect(text(row(el, 'allow_signup').querySelector('.kit-field-error'))).toBe('locked by the default');
      expect(button(el, 'Save')).toBeTruthy();
    });

    it('is read-only without write: no Edit, no Clear', async () => {
      const kept: ClientPolicy = { ...CRM, require_passkey: true };
      const { el } = await setup(client('crm', 'crm', ['read']), { def: DEF, crm: kept }, false);
      expect(button(el, 'Edit')).toBeUndefined();
      expect(el.textContent).toContain("crm's own value Passkey has no effect");
      expect(button(el, 'Clear')).toBeUndefined();
    });

    it('resets on another client and drops the late answer for the previous one', async () => {
      const wiki: ClientPolicy = { ...crm, allow_signup: false };
      const { fixture, el, api } = await setup(client('crm'), { def, crm, wiki });
      edit(fixture, el, 'signup');
      click(fixture, own(el, 'Allow sign-up'));
      const late = deferred<ClientPolicy>();
      api.policy.mockImplementationOnce(() => late.promise);
      fixture.componentRef.setInput('client', client('crm2', 'crm'));
      fixture.detectChanges();
      fixture.componentRef.setInput('client', client('wiki'));
      await settle(fixture);
      late.resolve({ ...crm, allow_signup: true });
      await settle(fixture);
      expect(button(section(el, 'signup'), 'Edit')).toBeTruthy();
      expect(own(el, 'Allow sign-up')!.getAttribute('aria-label')).toBe('Allow sign-up: off');
    });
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
      fixture.debugElement.queryAll(By.directive(FolderField)).at(-1)!.componentInstance.picked.emit(o);
      fixture.detectChanges();
    };

    it('names the clients admitting sign-ups, and warns without an existing folder', async () => {
      const { el } = await setup(null, { def: OPEN });
      expect(text(section(el, 'signup').querySelector('.signup-clients'))).toBe('Users who sign up can sign in to: wiki');
      expect(section(el, 'strength').querySelector('.signup-clients')).toBeNull();
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
      TestBed.resetTestingModule();
      const gone = await setup(null, { def: { ...OPEN, refs: {}, signup_clients: [] } });
      expect(text(section(gone.el, 'signup').querySelector('.kit-msg.warn'))).toBe('Sign-up is on, but there is no sign-up folder: nobody can sign up.');
      expect(text(row(gone.el, 'signup_folder_id').querySelector('.val'))).toBe('Folder deleted');
    });

    it('switches sign-up on without asking, and sends a picked folder by id', async () => {
      const { fixture, el, api } = await setup(null);
      edit(fixture, el, 'signup');
      click(fixture, toggle(el, 'Allow sign-up'));
      pick(fixture, OTHER);
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { allow_signup: true, signup_folder_id: OTHER.id });
    });

    it('warns on a client whose Who may sign in does not admit the folder', async () => {
      const crm: ClientPolicy = { ...CRM_OPEN, signup_admitted: false, signup_clients: [WIKI] };
      const { el } = await setup(client('crm'), { def: OPEN, crm });
      expect(text(section(el, 'signup').querySelector('.kit-msg.warn'))).toBe(
        'signups is not admitted under Who may sign in: users who sign up cannot sign in to crm until it or a folder above it is listed.',
      );
    });

    it('shows the default\'s folder beside the client\'s own, which a pick sets and × returns to the default', async () => {
      const { fixture, el, api } = await setup(client('crm'), { def: OPEN, crm: CRM_OPEN });
      const fields = () => [...el.querySelectorAll('[data-field="signup_folder_id"] idp-folder-field')].map((f) => text(f));
      expect(fields()).toEqual(['signups', 'Use default']);
      edit(fixture, el, 'signup');
      pick(fixture, OTHER);
      await save(fixture, el, 'signup');
      expect(api.patchPolicy).toHaveBeenCalledWith('crm', { signup_folder_id: OTHER.id });
      TestBed.resetTestingModule();
      const mine: ClientPolicy = { ...CRM_OPEN, signup_folder_id: OTHER.id, refs: { [OTHER.id]: OTHER, [SIGNUPS.id]: SIGNUPS } };
      const again = await setup(client('crm'), { def: OPEN, crm: mine });
      edit(again.fixture, again.el, 'signup');
      again.el.querySelector<HTMLButtonElement>('.val idp-folder-field button[aria-label="Clear Sign-up folder"]')!.click();
      again.fixture.detectChanges();
      await save(again.fixture, again.el, 'signup');
      expect(again.api.patchPolicy).toHaveBeenCalledWith('crm', { signup_folder_id: null });
    });
  });

  describe('configured fields', () => {
    it('pins a configured field in both modes and never sends it', async () => {
      const def: DefaultPolicy = { ...DEF, configured: { require_mfa: 'IDP_SETTING_REQUIRE_MFA' } };
      const { fixture, el, api } = await setup(null, { def });
      expect(text(row(el, 'level').querySelector('.lbl'))).toContain('Set by configuration (IDP_SETTING_REQUIRE_MFA)');
      edit(fixture, el);
      expect(step(el, 'Required sign-in', 'Passkey')!.disabled).toBe(true);
      click(fixture, step(el, 'Security key, touch only', 'Sign-in'));
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith(null, { passkey_key: 'sign-in' });
    });

    it('fixes every "Clients may override" toggle under a configured overridable list, tagged once', async () => {
      const def: DefaultPolicy = { ...DEF, configured: { overridable: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(null, { def });
      expect(section(el, 'strength').querySelectorAll('.colhead .pill')).toHaveLength(1);
      edit(fixture, el);
      expect([...el.querySelectorAll<HTMLInputElement>('input[role=switch][aria-label^="Clients may override"]')].every((i) => i.disabled)).toBe(true);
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

    it('offers no Edit in a section whose fields are all configured', async () => {
      const signup = { allow_signup: 'f', require_approval: 'f', signup_folder_id: 'f' };
      const { el } = await setup(null, { def: { ...DEF, configured: { ...signup, overridable: 'IDP_SETTINGS_FILE' } } });
      expect(button(section(el, 'signup'), 'Edit')).toBeUndefined();
      expect(button(section(el, 'strength'), 'Edit')).toBeTruthy();
    });
  });
});
