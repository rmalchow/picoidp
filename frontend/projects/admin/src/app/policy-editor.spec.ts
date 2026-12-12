import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AdminApi, type EffectivePolicy, type Policy, type PolicyPatch } from './admin-api';
import { FolderField } from './folder-field';
import { PolicyEditor, getsIn, wouldNeed } from './policy-editor';

/** What applies with nothing set: the built-ins. */
const EFF: EffectivePolicy = {
  passkey_first_factor: false, second_factor_required: true, second_factor_methods: ['totp', 'passkey'], second_factor_user_verification: false,
  mail_fallback: false, admin_require_second_factor: true, admin_second_factor_methods: [], admin_require_user_verification: false,
  admin_refuse_passkey_alone: false, admin_refuse_mail_fallback: false, allow_signup: false, require_approval: false, signup_folder_id: null,
};
const POLICY: Policy = {
  passkey_first_factor: null, second_factor_required: null, second_factor_methods: null, second_factor_user_verification: null, mail_fallback: null,
  admin_second_factor_methods: null, admin_require_user_verification: null, admin_refuse_passkey_alone: null, admin_refuse_mail_fallback: null,
  allow_signup: null, require_approval: null, signup_folder_id: null,
  effective: EFF, configured: {}, signup_clients: [], refs: {}, enrolment: { totp_only: 3, passkey_only: 2, both: 1, none: 4 },
};

async function setup(policy: Policy = POLICY, editable = true) {
  const api = {
    session: signal(null),
    policy: vi.fn(async () => structuredClone(policy)),
    patchPolicy: vi.fn(async (body: PolicyPatch) => ({ ...structuredClone(policy), ...body })),
  };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(PolicyEditor);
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
type Sec = 'sign-in' | 'admin' | 'sign-up';
const section = (el: HTMLElement, s: Sec) => el.querySelector<HTMLElement>(`section[data-section="${s}"]`)!;
const button = (el: HTMLElement, label: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.trim() === label);
const row = (el: HTMLElement, field: string) => el.querySelector<HTMLElement>(`[data-field="${field}"]`)!;
const toggle = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${name}"]`)!;
/** The "what gets in" table as [way, gets in] pairs. */
const table = (el: HTMLElement) => [...el.querySelectorAll('table.who tbody tr')].map((r) => [...r.querySelectorAll('td')].map((d) => text(d)));
const warning = (el: HTMLElement) => text(el.querySelector('.would-need'));
function click(fixture: ComponentFixture<unknown>, input: HTMLElement) {
  input.click();
  fixture.detectChanges();
}
function edit(fixture: ComponentFixture<unknown>, el: HTMLElement, s: Sec = 'sign-in') {
  button(section(el, s), 'Edit')!.click();
  fixture.detectChanges();
}
async function save(fixture: ComponentFixture<unknown>, el: HTMLElement, s: Sec = 'sign-in') {
  section(el, s).querySelector('form')!.dispatchEvent(new Event('submit'));
  await settle(fixture);
}

describe('getsIn', () => {
  const states = (eff: Parameters<typeof getsIn>[0]) => getsIn(eff).map((r) => [r.label, r.state]);

  it('sends a password on to a second factor while one is required, and lists each method', () => {
    expect(getsIn(EFF)).toEqual([
      { label: 'Password', state: 'no', text: '✗ then adds a second factor' },
      { label: 'Password + authenticator code (or recovery code)', state: 'ok', text: '✓' },
      { label: 'Password + passkey', state: 'ok', text: '✓' },
      { label: 'Password + code by mail, holding nothing that counts', state: 'off', text: '— off' },
      { label: 'Passkey with PIN, alone', state: 'off', text: '— off' },
    ]);
  });

  it('lets the password alone in while nothing is required, and names user verification', () => {
    expect(states({ ...EFF, second_factor_required: false, second_factor_methods: [], passkey_first_factor: true })).toEqual([
      ['Password', 'ok'],
      ['Password + authenticator code (or recovery code)', 'off'],
      ['Password + passkey', 'off'],
      ['Password + code by mail, holding nothing that counts', 'off'],
      ['Passkey with PIN, alone', 'ok'],
    ]);
    expect(states({ ...EFF, second_factor_methods: [], mail_fallback: true }).map((r) => r[1])).toEqual(['no', 'off', 'off', 'ok', 'off']);
    expect(getsIn({ ...EFF, second_factor_user_verification: true })[2].text).toBe('✓ with PIN or biometric');
  });
});

describe('wouldNeed', () => {
  const E = { totp_only: 3, passkey_only: 2, both: 1, none: 4 };
  const req = (methods: ('totp' | 'passkey')[], mail = false, required = true) => ({ second_factor_required: required, second_factor_methods: methods, mail_fallback: mail });

  it('counts the users getting in before and not after', () => {
    expect(wouldNeed(req(['totp', 'passkey']), req(['passkey']), E)).toBe(3);
    expect(wouldNeed(req(['totp', 'passkey']), req(['totp']), E)).toBe(2);
    expect(wouldNeed(req(['totp', 'passkey']), req([], true), E)).toBe(0); // holding nothing that counts, all use the mail code
    expect(wouldNeed(req(['totp', 'passkey']), req(['passkey'], true), E)).toBe(0);
    expect(wouldNeed(req(['totp'], false, false), req(['totp']), E)).toBe(2 + 4); // passkey only and none got in with the password alone
    expect(wouldNeed(req(['totp', 'passkey'], true), req(['totp', 'passkey']), E)).toBe(4); // those holding none used the mail code
  });

  it('counts nobody when nothing gets harder', () => {
    expect(wouldNeed(req(['totp', 'passkey']), req(['totp', 'passkey'], false, false), E)).toBe(0);
    expect(wouldNeed(req(['totp']), req(['totp', 'passkey']), E)).toBe(0);
  });
});

describe('PolicyEditor', () => {
  it('shows the built-ins, disabled while reading, one section edited at a time', async () => {
    const { fixture, el } = await setup();
    expect(text(section(el, 'sign-in').querySelector('h2'))).toBe('Sign-in');
    expect(text(section(el, 'admin').querySelector('h2'))).toBe('Admin app');
    expect(text(section(el, 'sign-up').querySelector('h2'))).toBe('Sign-up');
    expect(toggle(el, 'Password').checked).toBe(true);
    expect(toggle(el, 'Password').disabled).toBe(true);
    expect(toggle(el, 'Passkey alone').checked).toBe(false);
    expect(toggle(el, 'Required').checked).toBe(true);
    expect(toggle(el, 'Authenticator app').checked).toBe(true);
    expect(toggle(el, 'Passkey').checked).toBe(true);
    expect(toggle(el, 'Passkeys only with PIN or biometric').checked).toBe(false);
    expect(toggle(el, 'Email a code to users without one').checked).toBe(false);
    expect(toggle(el, 'Passkey').disabled).toBe(true);
    expect(table(el)).toEqual(getsIn(EFF).map((r) => [r.label, r.text]));
    expect(el.querySelector('.way-back')).toBeNull();
    edit(fixture, el);
    expect(toggle(el, 'Passkey').disabled).toBe(false);
    expect(toggle(el, 'Password').disabled).toBe(true); // always on
    expect(el.querySelector('.way-back')!.textContent!.replace(/\s+/g, ' ').trim()).toBe(
      'Only a setting your own sign-in meets. Way back: IDP_SETTING_SECOND_FACTOR_METHODS, IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS.',
    );
    expect(toggle(el, 'Sign-up open').disabled).toBe(true); // another section
    expect(button(section(el, 'sign-up'), 'Edit')).toBeUndefined();
    expect(button(section(el, 'admin'), 'Edit')).toBeUndefined();
    button(section(el, 'sign-in'), 'Cancel')!.click();
    fixture.detectChanges();
    expect(button(section(el, 'sign-up'), 'Edit')).toBeTruthy();
  });

  it('saves the methods as a list, the table and the count following the switches', async () => {
    const { fixture, el, api } = await setup();
    edit(fixture, el);
    expect(el.querySelector('.would-need')).toBeNull();
    click(fixture, toggle(el, 'Authenticator app'));
    expect(table(el)[1]).toEqual(['Password + authenticator code (or recovery code)', '— off']);
    expect(warning(el)).toBe('3 users would need to add another factor.');
    click(fixture, toggle(el, 'Email a code to users without one'));
    expect(el.querySelector('.would-need')).toBeNull(); // those holding no passkey use the mail code
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith({ second_factor_methods: ['passkey'], mail_fallback: true });
    expect(button(section(el, 'sign-in'), 'Edit')).toBeTruthy();
  });

  it('counts one user in the singular, and lets the password alone in while not required', async () => {
    const { fixture, el, api } = await setup({ ...POLICY, enrolment: { totp_only: 0, passkey_only: 1, both: 5, none: 0 } });
    edit(fixture, el);
    click(fixture, toggle(el, 'Passkey'));
    expect(warning(el)).toBe('1 user would need to add another factor.');
    click(fixture, toggle(el, 'Required'));
    expect(el.querySelector('.would-need')).toBeNull();
    expect(table(el)[0]).toEqual(['Password', '✓']);
    click(fixture, toggle(el, 'Passkeys only with PIN or biometric'));
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith({ second_factor_required: false, second_factor_methods: ['totp'], second_factor_user_verification: true });
  });

  it('saves the switch as passkey_first_factor; the built-in chosen again sends nothing', async () => {
    const { fixture, el, api } = await setup();
    edit(fixture, el);
    click(fixture, toggle(el, 'Passkey alone'));
    expect(table(el)[4]).toEqual(['Passkey with PIN, alone', '✓']);
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith({ passkey_first_factor: true });
    TestBed.resetTestingModule();
    const again = await setup();
    edit(again.fixture, again.el);
    click(again.fixture, toggle(again.el, 'Authenticator app'));
    click(again.fixture, toggle(again.el, 'Authenticator app'));
    await save(again.fixture, again.el);
    expect(again.api.patchPolicy).not.toHaveBeenCalled();
  });

  it('shows a refusal at the field it names, and keeps editing', async () => {
    const { fixture, el, api } = await setup();
    api.patchPolicy.mockRejectedValueOnce(
      new HttpErrorResponse({
        status: 403, error: { error: 'forbidden', message: 'sign in with what that setting accepts first', field: 'second_factor_methods' },
      }),
    );
    edit(fixture, el);
    click(fixture, toggle(el, 'Authenticator app'));
    await save(fixture, el);
    expect(text(row(el, 'second_factor_methods').querySelector('.kit-field-error'))).toBe('sign in with what that setting accepts first');
    expect(button(section(el, 'sign-in'), 'Save')).toBeTruthy();
    expect(toggle(el, 'Authenticator app').checked).toBe(false);
  });

  it('shows an error without a field above its section', async () => {
    const { fixture, el, api } = await setup();
    api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 500, error: { error: 'internal', message: 'something broke' } }));
    edit(fixture, el, 'sign-up');
    click(fixture, toggle(el, 'Sign-up open'));
    await save(fixture, el, 'sign-up');
    expect(text(section(el, 'sign-up').querySelector('.kit-msg.bad'))).toBe('Something went wrong. Please try again.') // by its code (kit apiText);
    expect(section(el, 'sign-in').querySelector('.kit-msg.bad')).toBeNull();
  });

  it('is read-only without write: no Edit, every control disabled', async () => {
    const { el } = await setup(POLICY, false);
    expect(button(el, 'Edit')).toBeUndefined();
    expect([...el.querySelectorAll<HTMLInputElement>('form input[type=checkbox]')].every((i) => i.disabled)).toBe(true);
  });

  describe('admin app', () => {
    it('shows Required on and never editable, and saves only its own changed fields', async () => {
      const { fixture, el, api } = await setup();
      expect(toggle(el, 'Admin app: Required').checked).toBe(true);
      expect(toggle(el, 'Admin app: Authenticator app').checked).toBe(false); // none on: the server's
      expect(toggle(el, 'Admin app: Refuse passkey alone: passkeys do not sign in alone on this server').disabled).toBe(true);
      expect(toggle(el, 'Admin app: Refuse code by mail: not offered by the server').checked).toBe(false);
      edit(fixture, el, 'admin');
      expect(toggle(el, 'Admin app: Required').disabled).toBe(true);
      expect(el.querySelector('.way-back')).toBeTruthy();
      click(fixture, toggle(el, 'Admin app: Passkey'));
      click(fixture, toggle(el, 'Admin app: Passkeys only with PIN or biometric'));
      await save(fixture, el, 'admin');
      expect(api.patchPolicy).toHaveBeenCalledWith({ admin_second_factor_methods: ['passkey'], admin_require_user_verification: true });
    });

    it('disables what the server does not offer or already enforces, with the reason', async () => {
      const { el } = await setup({
        ...POLICY, effective: { ...EFF, second_factor_methods: ['totp'], second_factor_user_verification: true, mail_fallback: true, passkey_first_factor: true },
      });
      const pk = toggle(el, 'Admin app: Passkey: not offered by the server');
      expect(pk.checked).toBe(false);
      expect(pk.disabled).toBe(true);
      expect(pk.closest('[title]')!.getAttribute('title')).toBe('not offered by the server');
      const uv = toggle(el, 'Admin app: Passkeys only with PIN or biometric: required by the server');
      expect(uv.checked).toBe(true);
      expect(toggle(el, 'Admin app: Refuse code by mail').disabled).toBe(true); // reading
      expect(toggle(el, 'Admin app: Refuse passkey alone')).toBeTruthy();
    });

    it('shows the break-glass off with its lock pill', async () => {
      const { el } = await setup({
        ...POLICY, effective: { ...EFF, admin_require_second_factor: false }, configured: { admin_require_second_factor: 'IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR' },
      });
      expect(toggle(el, 'Admin app: Required').checked).toBe(false);
      expect(text(row(el, 'admin_require_second_factor'))).toContain('Set by configuration (IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR)');
    });
  });

  describe('configured fields', () => {
    it('pins a configured field with its source and never sends it', async () => {
      const policy: Policy = {
        ...POLICY, second_factor_methods: ['totp'], effective: { ...EFF, second_factor_methods: ['passkey'] },
        configured: { second_factor_methods: 'IDP_SETTING_SECOND_FACTOR_METHODS' },
      };
      const { fixture, el, api } = await setup(policy);
      expect(text(row(el, 'second_factor_methods'))).toContain('Set by configuration (IDP_SETTING_SECOND_FACTOR_METHODS)');
      expect(row(el, 'second_factor_methods').querySelectorAll('.pill').length).toBe(1);
      expect(toggle(el, 'Passkey').checked).toBe(true); // what applies, not the stored value
      expect(toggle(el, 'Authenticator app').checked).toBe(false);
      edit(fixture, el);
      for (const m of ['Authenticator app', 'Passkey']) expect(toggle(el, m).disabled).toBe(true);
      click(fixture, toggle(el, 'Passkey alone'));
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith({ passkey_first_factor: true });
    });

    it('offers no Edit on a section configured throughout', async () => {
      const f = 'IDP_SETTINGS_FILE';
      const policy: Policy = {
        ...POLICY,
        configured: { passkey_first_factor: f, second_factor_required: f, second_factor_methods: f, second_factor_user_verification: f, mail_fallback: f },
      };
      const { el } = await setup(policy);
      expect(button(section(el, 'sign-in'), 'Edit')).toBeUndefined();
      expect(button(section(el, 'sign-up'), 'Edit')).toBeTruthy();
      expect(text(row(el, 'passkey_first_factor'))).toContain('Set by the settings file');
    });
  });

  describe('sign-up', () => {
    const SIGNUPS = { id: 'f-signups', kind: 'folder' as const, name: 'signups', path: [] };
    const OTHER = { id: 'f-guests', kind: 'folder' as const, name: 'guests', path: [] };
    const WIKI = { id: 'c-wiki', kind: 'client' as const, name: 'wiki' };
    const OPEN: Policy = {
      ...POLICY, allow_signup: true, signup_folder_id: SIGNUPS.id,
      effective: { ...EFF, allow_signup: true, signup_folder_id: SIGNUPS.id }, refs: { [SIGNUPS.id]: SIGNUPS }, signup_clients: [WIKI],
    };
    const pick = (fixture: ComponentFixture<unknown>, o: object) => {
      fixture.debugElement.query(By.directive(FolderField)).componentInstance.picked.emit(o);
      fixture.detectChanges();
    };

    it('names the clients admitting sign-ups and the folder, and warns without an existing folder', async () => {
      const { el } = await setup(OPEN);
      expect(text(section(el, 'sign-up').querySelector('.signup-clients'))).toBe('Users who sign up can sign in to: wiki');
      expect(text(row(el, 'signup_folder_id'))).toContain('New users land in');
      expect(text(row(el, 'signup_folder_id').querySelector('idp-folder-field'))).toContain('signups');
      expect(toggle(el, 'Sign-up open').checked).toBe(true);
      expect(toggle(el, 'Needs approval').checked).toBe(false);
      expect(el.querySelector('.kit-msg.warn')).toBeNull();
      TestBed.resetTestingModule();
      const gone = await setup({ ...OPEN, refs: {}, signup_clients: [] });
      expect(text(section(gone.el, 'sign-up').querySelector('.kit-msg.warn'))).toBe('Sign-up is on, but there is no sign-up folder: nobody can sign up.');
      expect(text(row(gone.el, 'signup_folder_id').querySelector('idp-folder-field'))).toBe('Folder deleted');
    });

    it('opens sign-up with approval, and sends a picked folder by id', async () => {
      const { fixture, el, api } = await setup();
      edit(fixture, el, 'sign-up');
      click(fixture, toggle(el, 'Sign-up open'));
      click(fixture, toggle(el, 'Needs approval'));
      pick(fixture, OTHER);
      await save(fixture, el, 'sign-up');
      expect(api.patchPolicy).toHaveBeenCalledWith({ allow_signup: true, require_approval: true, signup_folder_id: OTHER.id });
    });

    it('sends null for a cleared folder, and asks for the create permission', async () => {
      const { fixture, el, api } = await setup(OPEN);
      const field = fixture.debugElement.query(By.directive(FolderField)).componentInstance as FolderField;
      expect(field.need()).toBe('create');
      expect(field.refusal()).toBe('You may not create users here');
      edit(fixture, el, 'sign-up');
      field.cleared.emit();
      fixture.detectChanges();
      await save(fixture, el, 'sign-up');
      expect(api.patchPolicy).toHaveBeenCalledWith({ signup_folder_id: null });
    });
  });
});
