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
    const pills = () => [...el.querySelectorAll<HTMLElement>('.adm-fields .kit-pill')].map((p) => [p.textContent!.trim(), [...p.classList].sort().join(' '), p.title]);
    expect(switches()).toEqual([['Enabled', false, true]]);
    expect(pills()).toEqual([['Inactive', 'bad kit-pill', 'Disabled']]);
    expect(el.textContent).not.toContain('Second factor');
    edit();
    expect(switches()).toEqual([['Enabled', false, false]]);
    expect(pills()).toEqual([['Inactive', 'bad kit-pill', 'Disabled']]);
  });

  it('marks an unverified email beside its label in both modes, with nothing to change it', () => {
    const { el, edit } = render(USER_FIELDS, { ...alice, email_verified: false });
    const emailCell = () => [...el.querySelectorAll('.adm-fields > div')].find((d) => d.querySelector('.adm-label')!.textContent!.startsWith('Email'))!;
    const mark = () => emailCell().querySelector<HTMLElement>('.adm-label .kit-pill');
    expect(mark()?.textContent!.trim()).toBe('Unverified');
    expect(mark()?.title).toBe('The address has not been confirmed since it was last set');
    edit();
    expect(mark()?.textContent!.trim()).toBe('Unverified');
    expect(emailCell().querySelectorAll('input').length).toBe(1); // the address itself, no flag control
    TestBed.resetTestingModule();
    const verified = render(USER_FIELDS, { ...alice, email_verified: true });
    expect(verified.el.querySelector('.adm-label .kit-pill')).toBeNull();
  });

  it("shows an active user and a client's type as pills", () => {
    const { el } = render(USER_FIELDS, { ...alice, enabled: true, active: true });
    expect([...el.querySelectorAll('.adm-fields .kit-pill')].map((p) => [p.textContent!.trim(), [...p.classList].sort().join(' '), p.getAttribute('title')])).toEqual([['Active', 'kit-pill ok', null]]);
    TestBed.resetTestingModule();
    const c = render(CLIENT_FIELDS, { id: 'c', client_id: 'wiki', confidential: true, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true });
    expect([...c.el.querySelectorAll('.adm-fields .kit-pill')].map((p) => p.textContent!.trim())).toEqual(['Confidential']);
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

  it('groups a client as Identity, URLs, Protocol, Sign-in requirement; Groups format is disabled while groups are not sent', () => {
    const { el, edit, fixture } = render(CLIENT_FIELDS, { id: 'c', client_id: 'wiki', confidential: false, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: false, groups_format: 'name' });
    expect([...el.querySelectorAll('.adm-group')].map((h) => h.textContent)).toEqual(['Identity', 'URLs', 'Protocol', 'Sign-in requirement']);
    // Each group's first label; Protocol opens with Grant types, labelled like Groups claim below it.
    const heads = [...el.querySelectorAll('.adm-fields')].flatMap((g) => g.querySelector('.adm-label')?.textContent?.trim() ?? []);
    expect(heads).toEqual(['Client id', 'Launch URL', 'Grant types', 'Defaults']);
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

  it('offers Device flow on a public client and sends its URN on save (Device flow switched on)', async () => {
    const kubectl = { id: 'k', client_id: 'kubectl', confidential: false, redirect_uris: [], post_logout_redirect_uris: [], grant_types: ['refresh_token'], send_groups: true, groups_format: 'name' };
    const patch = vi.fn(async (_id: string, body: object) => ({ ...kubectl, ...body }));
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
    const fixture = TestBed.createComponent(AttrForm);
    fixture.componentRef.setInput('title', 'Client');
    fixture.componentRef.setInput('fields', CLIENT_FIELDS);
    fixture.componentRef.setInput('obj', kubectl);
    fixture.componentRef.setInput('editable', true);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const device = () => [...el.querySelectorAll('.adm-checks .adm-box')].find((b) => b.textContent!.includes('Device flow'))!;
    expect(device().getAttribute('title')).toBeNull();
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
    fixture.detectChanges();
    const sw = device().querySelector<HTMLInputElement>('input[role=switch]')!;
    expect(sw.disabled).toBe(false);
    sw.click();
    fixture.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
    expect(patch).toHaveBeenCalledWith('k', { grant_types: ['refresh_token', 'urn:ietf:params:oauth:grant-type:device_code'] });
  });

  it('holds the account choice as the third Protocol row, "Ask every time" in the same place viewed and edited, sent only when changed (Ask every time edited)', async () => {
    const harbor = { id: 'c', client_id: 'harbor', confidential: true, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true, groups_format: 'name', ask_every_time: false, implicit_consent: true };
    const patch = vi.fn(async (_id: string, body: object) => ({ ...harbor, ...body }));
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
    const fixture = TestBed.createComponent(AttrForm);
    fixture.componentRef.setInput('title', 'Client');
    fixture.componentRef.setInput('fields', CLIENT_FIELDS);
    fixture.componentRef.setInput('obj', harbor);
    fixture.componentRef.setInput('editable', true);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const protocol = () => {
      const group = [...el.querySelectorAll('.adm-group')].find((h) => h.textContent === 'Protocol')!;
      return [...group.nextElementSibling!.querySelectorAll(':scope > div')].map((d) => d.querySelector('.adm-label')!.textContent!.trim());
    };
    const ask = () => el.querySelector<HTMLInputElement>('input[role=switch][aria-label="Ask every time"]')!;
    const cellOf = () => ask().closest('.adm-fields > div')!;
    expect(protocol()).toEqual(['Grant types', 'Groups claim', 'Account choice', 'Consent', 'PKCE']);
    expect(cellOf().textContent).toContain('Ask every time');
    expect(cellOf().classList.contains('split')).toBe(true); // label beside the switch, as the rows above
    expect(ask().checked).toBe(false);
    const before = [...el.querySelectorAll('.adm-fields > div')].indexOf(cellOf());
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
    fixture.detectChanges();
    expect(protocol()).toEqual(['Grant types', 'Groups claim', 'Account choice', 'Consent', 'PKCE']);
    expect([...el.querySelectorAll('.adm-fields > div')].indexOf(cellOf())).toBe(before);
    expect(ask().disabled).toBe(false);
    ask().click();
    fixture.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
    expect(patch).toHaveBeenCalledWith('c', { ask_every_time: true });
  });

  it('holds the consent as the fourth Protocol row, "Implicit consent" in the same place viewed and edited, sent only when changed (Implicit consent edited)', async () => {
    const gitlab = { id: 'g', client_id: 'gitlab', confidential: true, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true, groups_format: 'name', ask_every_time: false, implicit_consent: true };
    const patch = vi.fn(async (_id: string, body: object) => ({ ...gitlab, ...body }));
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
    const fixture = TestBed.createComponent(AttrForm);
    fixture.componentRef.setInput('title', 'Client');
    fixture.componentRef.setInput('fields', CLIENT_FIELDS);
    fixture.componentRef.setInput('obj', gitlab);
    fixture.componentRef.setInput('editable', true);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const protocol = () => {
      const group = [...el.querySelectorAll('.adm-group')].find((h) => h.textContent === 'Protocol')!;
      return [...group.nextElementSibling!.querySelectorAll(':scope > div')].map((d) => d.querySelector('.adm-label')!.textContent!.trim());
    };
    const implicit = () => el.querySelector<HTMLInputElement>('input[role=switch][aria-label="Implicit consent"]')!;
    const cellOf = () => implicit().closest('.adm-fields > div')!;
    expect(protocol()).toEqual(['Grant types', 'Groups claim', 'Account choice', 'Consent', 'PKCE']);
    expect(cellOf().textContent).toContain('Implicit consent');
    expect(cellOf().classList.contains('split')).toBe(true);
    expect(implicit().checked).toBe(true);
    const before = [...el.querySelectorAll('.adm-fields > div')].indexOf(cellOf());
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
    fixture.detectChanges();
    expect(protocol()).toEqual(['Grant types', 'Groups claim', 'Account choice', 'Consent', 'PKCE']);
    expect([...el.querySelectorAll('.adm-fields > div')].indexOf(cellOf())).toBe(before);
    implicit().click();
    fixture.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
    expect(patch).toHaveBeenCalledWith('g', { implicit_consent: false });
    fixture.componentRef.setInput('obj', { ...gitlab, implicit_consent: false }); // the saved answer, as the editor passes it on
    fixture.detectChanges();
    expect(implicit().checked).toBe(false);
    expect([...el.querySelectorAll('.adm-fields > div')].indexOf(cellOf())).toBe(before);
  });

  it('holds PKCE as the fifth Protocol row, "Require PKCE" switched off and sent for a confidential client (PKCE switched off)', async () => {
    const legacy = { id: 'l', client_id: 'legacy', confidential: true, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true, groups_format: 'name', ask_every_time: false, implicit_consent: false, require_pkce: true };
    const patch = vi.fn(async (_id: string, body: object) => ({ ...legacy, ...body }));
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
    const fixture = TestBed.createComponent(AttrForm);
    fixture.componentRef.setInput('title', 'Client');
    fixture.componentRef.setInput('fields', CLIENT_FIELDS);
    fixture.componentRef.setInput('obj', legacy);
    fixture.componentRef.setInput('editable', true);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const pkce = () => el.querySelector<HTMLInputElement>('input[role=switch][aria-label="Require PKCE"]')!;
    expect(pkce().checked).toBe(true);
    expect(pkce().closest('.adm-fields > div')!.textContent).toContain('cannot send PKCE');
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
    fixture.detectChanges();
    pkce().click();
    fixture.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await fixture.whenStable();
    expect(patch).toHaveBeenCalledWith('l', { require_pkce: false });
  });

  it('shows "Require PKCE" on and disabled for a public client (PKCE for a public client)', () => {
    const spa = { id: 's', client_id: 'spa', confidential: false, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true, groups_format: 'name', ask_every_time: false, implicit_consent: false, require_pkce: true };
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null) } }] });
    const fixture = TestBed.createComponent(AttrForm);
    fixture.componentRef.setInput('title', 'Client');
    fixture.componentRef.setInput('fields', CLIENT_FIELDS);
    fixture.componentRef.setInput('obj', spa);
    fixture.componentRef.setInput('editable', true);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
    fixture.detectChanges();
    const pkce = el.querySelector<HTMLInputElement>('input[role=switch][aria-label^="Require PKCE"]')!;
    expect(pkce.checked).toBe(true);
    expect(pkce.disabled).toBe(true);
    expect(pkce.getAttribute('aria-label')).toBe('Require PKCE: Always required for a public client');
  });

  describe('client sign-in requirement', () => {
    const SERVER = { second_factor_required: false, second_factor_methods: ['totp', 'passkey'], second_factor_user_verification: false, passkey_first_factor: true, mail_fallback: true };
    const gitlab = (over: object = {}, server: object = {}) => ({
      id: 'c', client_id: 'gitlab', confidential: true, redirect_uris: [], post_logout_redirect_uris: [], grant_types: [], send_groups: true, groups_format: 'name',
      require_second_factor: false, second_factor_methods: [], require_user_verification: false, refuse_passkey_alone: false, refuse_mail_fallback: false,
      server_requirement: { ...SERVER, ...server }, ...over,
    });
    const sw = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${name}"]`)!;

    it('sends the switches changed', async () => {
      const patch = vi.fn(async (_id: string, body: object) => ({ ...gitlab(), ...body }));
      TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
      const fixture = TestBed.createComponent(AttrForm);
      fixture.componentRef.setInput('title', 'Client');
      fixture.componentRef.setInput('fields', CLIENT_FIELDS);
      fixture.componentRef.setInput('obj', gitlab());
      fixture.componentRef.setInput('editable', true);
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
      fixture.detectChanges();
      sw(el, "Use the server's sign-in requirement").click(); // off: the five become the client's own
      fixture.detectChanges();
      sw(el, 'Require a second factor').click();
      fixture.detectChanges();
      const methods = [...el.querySelectorAll('.adm-checks[aria-label="Methods"] input[role=switch]')] as HTMLInputElement[];
      expect(methods.map((m) => m.checked)).toEqual([true, true]); // started from the server's
      methods[0].click(); // Authenticator app off
      fixture.detectChanges();
      el.querySelector('form')!.dispatchEvent(new Event('submit'));
      await fixture.whenStable();
      expect(patch).toHaveBeenCalledWith('c', { require_second_factor: true, second_factor_methods: ['passkey'] });
    });

    it('shows what the server enforces on and disabled, and what it does not offer off and disabled, with the reason', () => {
      const { el, edit, fixture } = render(CLIENT_FIELDS, gitlab({}, { second_factor_required: true, second_factor_methods: ['totp'], mail_fallback: false }));
      edit();
      const req = sw(el, 'Require a second factor: Required by the server');
      expect(req.checked).toBe(true);
      expect(req.disabled).toBe(true);
      expect(req.closest('[title]')!.getAttribute('title')).toBe('Required by the server');
      const pk = sw(el, 'Passkey: Not offered by the server');
      expect(pk.checked).toBe(false);
      expect(pk.disabled).toBe(true);
      expect(sw(el, 'Refuse the code by mail: Not offered by the server').disabled).toBe(true);
      expect(sw(el, "Refuse a passkey alone: The server's setting").getAttribute('aria-readonly')).toBe('true');
      sw(el, "Use the server's sign-in requirement").click();
      fixture.detectChanges();
      expect(sw(el, 'Refuse a passkey alone').disabled).toBe(false);
      expect(sw(el, 'Require a second factor: Required by the server').checked).toBe(true); // locked either way
    });

    it("shows a client storing none of the five as using the server's, faded, in both modes", () => {
      const { el, edit } = render(CLIENT_FIELDS, gitlab({}, { second_factor_user_verification: false, second_factor_methods: ['totp', 'passkey'] }));
      const defaults = () => sw(el, "Use the server's sign-in requirement");
      const faded = () => [...el.querySelectorAll<HTMLInputElement>('.adm-box.dim input[role=switch]')].map((i) => [i.getAttribute('aria-label'), i.checked]);
      expect(defaults().checked).toBe(true);
      const shown = [
        ['Require a second factor: The server\'s setting', false],
        ['Authenticator app: The server\'s setting', true],
        ['Passkey: The server\'s setting', true],
        ['Passkeys only with PIN or biometric: The server\'s setting', false],
        ['Refuse a passkey alone: The server\'s setting', false],
        ['Refuse the code by mail: The server\'s setting', false],
      ];
      expect(faded()).toEqual(shown);
      edit();
      expect(defaults().disabled).toBe(false);
      expect(faded()).toEqual(shown);
      TestBed.resetTestingModule();
      const own = render(CLIENT_FIELDS, gitlab({ refuse_mail_fallback: true }));
      expect(sw(own.el, "Use the server's sign-in requirement").checked).toBe(false);
      expect(own.el.querySelectorAll('.adm-box.dim input[role=switch]').length).toBe(0);
    });

    it("sends the five emptied when the server's are used again, never the toggle itself", async () => {
      const obj = gitlab({ require_second_factor: true, second_factor_methods: ['passkey'], refuse_mail_fallback: true });
      const patch = vi.fn(async (_id: string, body: object) => ({ ...obj, ...body }));
      TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
      const fixture = TestBed.createComponent(AttrForm);
      fixture.componentRef.setInput('title', 'Client');
      fixture.componentRef.setInput('fields', CLIENT_FIELDS);
      fixture.componentRef.setInput('obj', obj);
      fixture.componentRef.setInput('editable', true);
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
      fixture.detectChanges();
      sw(el, "Use the server's sign-in requirement").click();
      fixture.detectChanges();
      el.querySelector('form')!.dispatchEvent(new Event('submit'));
      await fixture.whenStable();
      expect(patch).toHaveBeenCalledWith('c', { require_second_factor: false, second_factor_methods: [], refuse_mail_fallback: false });
    });

    it('lets a stored method the server no longer offers be switched off, never on again', async () => {
      const obj = gitlab({ second_factor_methods: ['passkey'] }, { second_factor_methods: ['totp'] });
      const patch = vi.fn(async (_id: string, body: object) => ({ ...obj, ...body }));
      TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
      const fixture = TestBed.createComponent(AttrForm);
      fixture.componentRef.setInput('title', 'Client');
      fixture.componentRef.setInput('fields', CLIENT_FIELDS);
      fixture.componentRef.setInput('obj', obj);
      fixture.componentRef.setInput('editable', true);
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
      fixture.detectChanges();
      const passkey = () => [...el.querySelectorAll<HTMLInputElement>('.adm-checks[aria-label="Methods"] input[role=switch]')][1];
      expect(passkey().checked).toBe(true);
      expect(passkey().disabled).toBe(false);
      passkey().click();
      fixture.detectChanges();
      expect(passkey().disabled).toBe(true); // off now: the server does not offer it
      el.querySelector('form')!.dispatchEvent(new Event('submit'));
      await fixture.whenStable();
      expect(patch).toHaveBeenCalledWith('c', { second_factor_methods: [] });
    });

    it('lets the stored method be swapped for one the server offers', async () => {
      const obj = gitlab({ second_factor_methods: ['passkey'] }, { second_factor_methods: ['totp'] });
      const patch = vi.fn(async (_id: string, body: object) => ({ ...obj, ...body }));
      TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session: signal(null), patch } }] });
      const fixture = TestBed.createComponent(AttrForm);
      fixture.componentRef.setInput('title', 'Client');
      fixture.componentRef.setInput('fields', CLIENT_FIELDS);
      fixture.componentRef.setInput('obj', obj);
      fixture.componentRef.setInput('editable', true);
      fixture.detectChanges();
      const el = fixture.nativeElement as HTMLElement;
      [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.includes('Edit'))!.click();
      fixture.detectChanges();
      const sws = () => [...el.querySelectorAll<HTMLInputElement>('.adm-checks[aria-label="Methods"] input[role=switch]')];
      sws()[1].click(); // Passkey off
      fixture.detectChanges();
      sws()[0].click(); // Authenticator app on
      fixture.detectChanges();
      el.querySelector('form')!.dispatchEvent(new Event('submit'));
      await fixture.whenStable();
      expect(patch).toHaveBeenCalledWith('c', { second_factor_methods: ['totp'] });
    });

    it('warns of a stored method the server no longer offers', () => {
      const { el } = render(CLIENT_FIELDS, gitlab({ second_factor_methods: ['passkey'] }, { second_factor_methods: ['totp'] }));
      const mark = el.querySelector<HTMLElement>('.adm-label .kit-pill.warn')!;
      expect(mark.textContent!.trim()).toBe('No longer counts');
      expect(mark.title).toBe('The server no longer offers passkey');
    });
  });
});
