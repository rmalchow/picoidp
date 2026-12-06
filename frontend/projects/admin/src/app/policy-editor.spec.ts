import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import { AdminApi, type EffectivePolicy, type Policy, type PolicyPatch } from './admin-api';
import { FolderField } from './folder-field';
import { PolicyEditor, getsIn, wouldNeed } from './policy-editor';

/** What applies with nothing set: the built-ins. */
const EFF: EffectivePolicy = { second_factors: ['totp', 'passkey'], passkey_sign_in: false, allow_signup: false, require_approval: false, signup_folder_id: null };
const POLICY: Policy = {
  second_factors: null, passkey_sign_in: null, allow_signup: null, require_approval: null, signup_folder_id: null,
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
const section = (el: HTMLElement, s: 'sign-in' | 'sign-up') => el.querySelector<HTMLElement>(`section[data-section="${s}"]`)!;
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
function edit(fixture: ComponentFixture<unknown>, el: HTMLElement, s: 'sign-in' | 'sign-up' = 'sign-in') {
  button(section(el, s), 'Edit')!.click();
  fixture.detectChanges();
}
async function save(fixture: ComponentFixture<unknown>, el: HTMLElement, s: 'sign-in' | 'sign-up' = 'sign-in') {
  section(el, s).querySelector('form')!.dispatchEvent(new Event('submit'));
  await settle(fixture);
}

describe('getsIn', () => {
  const states = (eff: Parameters<typeof getsIn>[0]) => getsIn(eff).map((r) => [r.label, r.state]);

  it('sends a password on to a second factor while any is on, and lists each method', () => {
    expect(getsIn(EFF)).toEqual([
      { label: 'Password', state: 'no', text: '✗ then adds a second factor' },
      { label: 'Password + authenticator code (or recovery code)', state: 'ok', text: '✓' },
      { label: 'Password + passkey', state: 'ok', text: '✓' },
      { label: 'Password + code by mail', state: 'off', text: '— off' },
      { label: 'Passkey with PIN, alone', state: 'off', text: '— off' },
    ]);
  });

  it('lets the password alone in with every second factor off', () => {
    expect(states({ second_factors: [], passkey_sign_in: true })).toEqual([
      ['Password', 'ok'],
      ['Password + authenticator code (or recovery code)', 'off'],
      ['Password + passkey', 'off'],
      ['Password + code by mail', 'off'],
      ['Passkey with PIN, alone', 'ok'],
    ]);
    expect(states({ second_factors: ['mail'], passkey_sign_in: false }).map((r) => r[1])).toEqual(['no', 'off', 'off', 'ok', 'off']);
  });
});

describe('wouldNeed', () => {
  const E = { totp_only: 3, passkey_only: 2, both: 1, none: 4 };

  it('counts the users meeting the setting before and not after', () => {
    expect(wouldNeed(['totp', 'passkey'], ['passkey'], E)).toBe(3);
    expect(wouldNeed(['totp', 'passkey'], ['totp'], E)).toBe(2);
    expect(wouldNeed(['totp', 'passkey'], ['mail'], E)).toBe(0); // holding nothing switched on, all use the mail code
    expect(wouldNeed(['totp', 'passkey'], ['passkey', 'mail'], E)).toBe(0);
    expect(wouldNeed([], ['totp'], E)).toBe(2 + 4); // passkey only and none met the password alone
    expect(wouldNeed(['totp', 'passkey', 'mail'], ['totp', 'passkey'], E)).toBe(4); // those holding none used the mail code
  });

  it('counts nobody when nothing gets harder', () => {
    expect(wouldNeed(['totp', 'passkey'], [], E)).toBe(0);
    expect(wouldNeed(['totp'], ['totp', 'passkey'], E)).toBe(0);
    expect(wouldNeed(['totp', 'passkey'], ['totp', 'passkey'], E)).toBe(0);
  });
});

describe('PolicyEditor', () => {
  it('shows the built-ins, disabled while reading, one section edited at a time', async () => {
    const { fixture, el } = await setup();
    expect(text(section(el, 'sign-in').querySelector('h2'))).toBe('Sign-in');
    expect(text(section(el, 'sign-up').querySelector('h2'))).toBe('Sign-up');
    expect(toggle(el, 'Password').checked).toBe(true);
    expect(toggle(el, 'Password').disabled).toBe(true);
    expect(toggle(el, 'Passkey alone').checked).toBe(false);
    expect(toggle(el, 'Authenticator app').checked).toBe(true);
    expect(toggle(el, 'Passkey').checked).toBe(true);
    expect(toggle(el, 'Code by mail').checked).toBe(false);
    expect(toggle(el, 'Passkey').disabled).toBe(true);
    expect(text(row(el, 'second_factors'))).not.toContain('Required for everyone');
    expect(text(row(el, 'second_factors'))).not.toContain('whoever reads the mailbox');
    expect(table(el)).toEqual(getsIn(EFF).map((r) => [r.label, r.text]));
    expect(el.querySelector('.way-back')).toBeNull();
    edit(fixture, el);
    expect(toggle(el, 'Passkey').disabled).toBe(false);
    expect(toggle(el, 'Password').disabled).toBe(true); // always on
    expect(el.querySelector('.way-back')!.textContent!.replace(/\s+/g, ' ').trim()).toBe(
      'Only a setting your own sign-in meets. Way back: IDP_SETTING_SECOND_FACTORS.',
    );
    expect(el.querySelector('.way-back code')!.textContent).toBe('IDP_SETTING_SECOND_FACTORS');
    expect(toggle(el, 'Sign-up open').disabled).toBe(true); // the other section
    expect(button(section(el, 'sign-up'), 'Edit')).toBeUndefined();
    button(section(el, 'sign-in'), 'Cancel')!.click();
    fixture.detectChanges();
    expect(button(section(el, 'sign-up'), 'Edit')).toBeTruthy();
  });

  it('saves the second factors as a list, the table and the count following the switches', async () => {
    const { fixture, el, api } = await setup();
    edit(fixture, el);
    expect(el.querySelector('.would-need')).toBeNull();
    click(fixture, toggle(el, 'Authenticator app'));
    expect(table(el)[1]).toEqual(['Password + authenticator code (or recovery code)', '— off']);
    expect(warning(el)).toBe('3 users would need to add another factor.');
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith({ second_factors: ['passkey'] });
    expect(button(section(el, 'sign-in'), 'Edit')).toBeTruthy();
    expect(el.querySelector('.would-need')).toBeNull();
  });

  it('counts one user in the singular, and lets the password alone in with everything off', async () => {
    const { fixture, el, api } = await setup({ ...POLICY, enrolment: { totp_only: 0, passkey_only: 1, both: 5, none: 0 } });
    edit(fixture, el);
    click(fixture, toggle(el, 'Passkey'));
    expect(warning(el)).toBe('1 user would need to add another factor.');
    click(fixture, toggle(el, 'Authenticator app'));
    expect(el.querySelector('.would-need')).toBeNull(); // nothing required: everyone gets in
    expect(table(el)[0]).toEqual(['Password', '✓']);
    click(fixture, toggle(el, 'Code by mail'));
    click(fixture, toggle(el, 'Passkey'));
    expect(toggle(el, 'Passkey').checked).toBe(true);
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith({ second_factors: ['passkey', 'mail'] }); // canonical order
  });

  it('saves the switch as passkey_sign_in; the built-in chosen again sends nothing', async () => {
    const { fixture, el, api } = await setup();
    edit(fixture, el);
    click(fixture, toggle(el, 'Passkey alone'));
    expect(table(el)[4]).toEqual(['Passkey with PIN, alone', '✓']);
    await save(fixture, el);
    expect(api.patchPolicy).toHaveBeenCalledWith({ passkey_sign_in: true });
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
        status: 403, error: { error: 'forbidden', message: 'sign in with a factor that setting accepts first', field: 'second_factors' },
      }),
    );
    edit(fixture, el);
    click(fixture, toggle(el, 'Authenticator app'));
    await save(fixture, el);
    expect(text(row(el, 'second_factors').querySelector('.kit-field-error'))).toBe('sign in with a factor that setting accepts first');
    expect(button(section(el, 'sign-in'), 'Save')).toBeTruthy();
    expect(toggle(el, 'Authenticator app').checked).toBe(false);
  });

  it('shows an error without a field above its section', async () => {
    const { fixture, el, api } = await setup();
    api.patchPolicy.mockRejectedValueOnce(new HttpErrorResponse({ status: 500, error: { error: 'internal', message: 'something broke' } }));
    edit(fixture, el, 'sign-up');
    click(fixture, toggle(el, 'Sign-up open'));
    await save(fixture, el, 'sign-up');
    expect(text(section(el, 'sign-up').querySelector('.kit-msg.bad'))).toBe('something broke');
    expect(section(el, 'sign-in').querySelector('.kit-msg.bad')).toBeNull();
  });

  it('is read-only without write: no Edit, every control disabled', async () => {
    const { el } = await setup(POLICY, false);
    expect(button(el, 'Edit')).toBeUndefined();
    expect([...el.querySelectorAll<HTMLInputElement>('form input[type=checkbox]')].every((i) => i.disabled)).toBe(true);
  });

  describe('configured fields', () => {
    it('pins a configured field with its source and never sends it', async () => {
      const policy: Policy = {
        ...POLICY, second_factors: ['totp'], effective: { ...EFF, second_factors: ['passkey'] }, configured: { second_factors: 'IDP_SETTING_SECOND_FACTORS' },
      };
      const { fixture, el, api } = await setup(policy);
      expect(text(row(el, 'second_factors'))).toContain('Set by configuration (IDP_SETTING_SECOND_FACTORS)');
      expect(row(el, 'second_factors').querySelectorAll('.pill').length).toBe(1);
      expect(toggle(el, 'Passkey').checked).toBe(true); // what applies, not the stored value
      expect(toggle(el, 'Authenticator app').checked).toBe(false);
      edit(fixture, el);
      for (const m of ['Authenticator app', 'Passkey', 'Code by mail']) expect(toggle(el, m).disabled).toBe(true);
      click(fixture, toggle(el, 'Passkey alone'));
      await save(fixture, el);
      expect(api.patchPolicy).toHaveBeenCalledWith({ passkey_sign_in: true });
    });

    it('offers no Edit on a section configured throughout', async () => {
      const policy: Policy = { ...POLICY, configured: { second_factors: 'IDP_SETTINGS_FILE', passkey_sign_in: 'IDP_SETTINGS_FILE' } };
      const { el } = await setup(policy);
      expect(button(section(el, 'sign-in'), 'Edit')).toBeUndefined();
      expect(button(section(el, 'sign-up'), 'Edit')).toBeTruthy();
      expect(text(row(el, 'passkey_sign_in'))).toContain('Set by the settings file');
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
