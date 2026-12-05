import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type LoginTheme } from './admin-api';
import { ThemeEditor } from './theme-editor';

const empty: LoginTheme = { wordmark: '', heading: '', message: '', accent: '', logo: null, background: null, updated_at: null, configured: {} };
const acmeLogo = { url: '/theme/def/logo?v=1', content_type: 'image/png' };
const crmLogo = { url: '/theme/crm/logo?v=2', content_type: 'image/png' };
const DEF: LoginTheme = { ...empty, wordmark: 'ACME', heading: 'Sign in to ACME', message: 'Use your company account.', accent: '#0b5cad', logo: acmeLogo };
const CRM: LoginTheme = { ...empty, heading: 'Sign in to Sales CRM', logo: crmLogo };

const client = (id: string, client_id = id, permissions = ['read', 'write']) => ({ id, kind: 'client', name: client_id, client_id, permissions }) as unknown as ClientObj;

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

const ALL = ['wordmark', 'heading', 'message', 'accent', 'logo', 'background'] as const;

/** The answer GET would give for id: the default's with its override list, a client's with the default's values and its locks. */
function answer(themes: Record<string, LoginTheme>, id: string | null): LoginTheme {
  const def = themes['def'] ?? empty;
  if (id === null) return structuredClone({ overridable: [...ALL], ...def });
  const own = themes[id] ?? empty;
  const { wordmark, heading, message, accent, logo, background } = def;
  return structuredClone({ locked: [], ...own, default: { wordmark, heading, message, accent, logo, background } });
}

async function setup(c: ClientObj | null, themes: Record<string, LoginTheme> = { def: DEF, crm: CRM }, editable = true) {
  const api = {
    session: signal(null),
    theme: vi.fn(async (id: string | null) => answer(themes, id)),
    patchTheme: vi.fn(async (id: string | null, body: Partial<LoginTheme>) => ({ ...answer(themes, id), ...body })),
    putThemeImage: vi.fn(),
    deleteThemeImage: vi.fn(),
  };
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const fixture = TestBed.createComponent(ThemeEditor);
  fixture.componentRef.setInput('client', c);
  fixture.componentRef.setInput('editable', editable);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  return { fixture, el, api };
}

async function settle(fixture: ComponentFixture<unknown>) {
  fixture.detectChanges();
  await fixture.whenStable();
  await new Promise((r) => setTimeout(r)); // the editor's loads and writes are plain promises
  fixture.detectChanges();
}

const button = (el: HTMLElement, text: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.trim() === text);
/** Each field row: its label and what its right column holds (reset, lock or the override toggle). */
const rows = (el: HTMLElement) =>
  [...el.querySelectorAll('.row:not(.colhead):not(.pv)')].map((r) => {
    const side = r.querySelector('.side')!;
    const what = side.querySelector('button[title="Use the default"]') ? 'reset' : side.querySelector('idp-icon.lock') ? 'lock' : side.querySelector('idp-toggle') ? 'toggle' : '';
    return [r.querySelector('.lbl .adm-label')!.textContent!.trim(), what];
  });
const field = (el: HTMLElement, k: string) => el.querySelector<HTMLInputElement>(`input[id$="-${k}"], textarea[id$="-${k}"]`)!;
const switchOf = (el: HTMLElement, name: string) => el.querySelector<HTMLInputElement>(`input[role=switch][aria-label="${name}"]`)!;
function type(el: HTMLElement, sel: string, v: string) {
  const i = el.querySelector<HTMLInputElement>(sel)!;
  i.value = v;
  i.dispatchEvent(new Event('input'));
}
async function save(fixture: ComponentFixture<unknown>, el: HTMLElement) {
  el.querySelector('form')!.dispatchEvent(new Event('submit'));
  await settle(fixture);
}
async function pick(fixture: ComponentFixture<unknown>, el: HTMLElement, name: string, file: File) {
  const input = el.querySelector<HTMLInputElement>(`input[type=file][aria-label="${name}"]`)!;
  Object.defineProperty(input, 'files', { value: [file], configurable: true });
  input.dispatchEvent(new Event('change'));
  await settle(fixture);
}

describe('ThemeEditor', () => {
  it('shows own values plainly and followed ones as the default\'s value in the inherited look, in the same places when editing', async () => {
    const { fixture, el } = await setup(client('crm'));
    const before = rows(el);
    expect(before).toEqual([
      ['Wordmark', ''],
      ['Heading', ''],
      ['Message', ''],
      ['Accent', ''],
      ['Logo', ''],
      ['Background', ''],
    ]);
    expect(field(el, 'wordmark').value).toBe('ACME');
    expect(field(el, 'wordmark').classList).toContain('inh');
    expect(field(el, 'wordmark').getAttribute('aria-description')).toBe('Follows the default');
    expect(field(el, 'wordmark').readOnly).toBe(true);
    expect(field(el, 'heading').value).toBe('Sign in to Sales CRM');
    expect(field(el, 'heading').classList).not.toContain('inh');
    expect(el.querySelector('.swatch')!.classList).toContain('inherit');
    expect(el.querySelector('input[role=switch]')).toBeNull();
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(rows(el)).toEqual([
      ['Wordmark', ''],
      ['Heading', 'reset'],
      ['Message', ''],
      ['Accent', ''],
      ['Logo', 'reset'],
      ['Background', ''],
    ]);
    expect(field(el, 'heading').readOnly).toBe(false);
  });

  it('shows the built-in values on the default where it sets nothing, and the override column', async () => {
    const { el } = await setup(null, { def: empty });
    expect(field(el, 'heading').value).toBe('');
    expect(field(el, 'heading').placeholder).toBe('Sign in');
    expect(el.querySelector('.colhead')!.textContent).toContain('Clients may override');
    expect(rows(el).map((r) => r[1])).toEqual(['toggle', 'toggle', 'toggle', 'toggle', 'toggle', 'toggle']);
    expect(switchOf(el, 'Clients may override the logo').checked).toBe(true);
    expect(switchOf(el, 'Clients may override the logo').disabled).toBe(true);
  });

  it('sends only the changed field', async () => {
    const { fixture, el, api } = await setup(null, { def: empty });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=wordmark]', 'ACME');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith(null, { wordmark: 'ACME' });
    expect(button(el, 'Edit')).toBeTruthy();
  });

  it("resetting a client's heading sends an empty string; a typed accent becomes its own", async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.value).toBe('#0b5cad');
    type(el, 'input[aria-label="Accent hex"]', ' #C2410C ');
    el.querySelector<HTMLButtonElement>('button[aria-label="Use the default heading"]')!.click();
    fixture.detectChanges();
    expect(field(el, 'heading').value).toBe('Sign in to ACME');
    expect(field(el, 'heading').classList).toContain('inh');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { heading: '', accent: '#c2410c' });
  });

  it('saves a light accent', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[aria-label="Accent hex"]', '#f59e0b');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith(null, { accent: '#f59e0b' });
  });

  it('holds a picked image until Save, sends it before the texts, and takes only the images from its answer', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    const bg = { url: '/theme/crm/background?v=9', content_type: 'image/jpeg' };
    const put = deferred<LoginTheme>();
    api.putThemeImage.mockReturnValueOnce(put.promise);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=heading]', 'CRM sign-in');
    const file = new File(['x'], 'bg.jpg', { type: 'image/jpeg' });
    await pick(fixture, el, 'Upload background', file);
    expect(api.putThemeImage).not.toHaveBeenCalled();
    expect(el.querySelector('img.thumb.background')).toBeTruthy();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    await settle(fixture);
    expect(api.putThemeImage).toHaveBeenCalledWith('crm', 'background', file);
    expect(api.patchTheme).not.toHaveBeenCalled();
    expect(button(el, 'Save')!.disabled).toBe(true); // one save at a time
    // Someone else saved a wordmark meanwhile: the image answer carries it, the editor does not take it.
    put.resolve({ ...answer({ def: DEF, crm: CRM }, 'crm'), wordmark: 'Other', background: bg, updated_at: '2026-12-04T10:00:00Z' });
    await settle(fixture);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { heading: 'CRM sign-in' });
  });

  it('refuses a file of another type at once', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    await pick(fixture, el, 'Upload logo', new File(['x'], 'a.gif', { type: 'image/gif' }));
    expect(api.putThemeImage).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Choose a PNG, JPEG or WebP image.');
  });

  it('removes an image on the default only on Save', async () => {
    const { fixture, el, api } = await setup(null);
    expect(el.querySelector('button[aria-label="Remove logo"]')).toBeNull();
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    api.deleteThemeImage.mockResolvedValueOnce({ ...answer({ def: DEF }, null), logo: null });
    el.querySelector<HTMLButtonElement>('button[aria-label="Remove logo"]')!.click();
    fixture.detectChanges();
    expect(api.deleteThemeImage).not.toHaveBeenCalled();
    expect(el.querySelector('img.thumb.logo')).toBeNull();
    await save(fixture, el);
    expect(api.deleteThemeImage).toHaveBeenCalledWith(null, 'logo');
    expect(api.patchTheme).not.toHaveBeenCalled();
    expect(el.querySelector('img.thumb.logo')).toBeNull();
  });

  it('is read-only without write', async () => {
    const { el } = await setup(client('crm', 'crm', ['read']), undefined, false);
    expect(button(el, 'Edit')).toBeUndefined();
    expect(el.querySelector('input[type=file]')).toBeNull();
    expect(el.querySelector('button[aria-label^="Remove"]')).toBeNull();
    expect(el.querySelector('button[title="Use the default"]')).toBeNull();
    expect(field(el, 'heading').readOnly).toBe(true);
    expect(field(el, 'heading').value).toBe('Sign in to Sales CRM');
  });

  it('previews the typed heading before saving', async () => {
    const { fixture, el } = await setup(client('crm'));
    expect(el.querySelector('idp-theme-preview .heading')!.textContent).toBe('Sign in to Sales CRM');
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=heading]', 'CRM sign-in');
    fixture.detectChanges();
    expect(el.querySelector('idp-theme-preview .heading')!.textContent).toBe('CRM sign-in');
  });

  it('resets on another client and drops the late answer for the previous one', async () => {
    const wiki: LoginTheme = { ...empty, heading: 'Wiki sign-in' };
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: CRM, wiki });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=heading]', 'typed for crm');
    const late = deferred<LoginTheme>();
    api.theme.mockImplementationOnce(() => late.promise);
    // crm again, slowly; then wiki before that answer arrives.
    fixture.componentRef.setInput('client', client('crm2', 'crm'));
    fixture.detectChanges();
    fixture.componentRef.setInput('client', client('wiki'));
    await settle(fixture);
    late.resolve({ ...answer({ def: DEF, crm: CRM }, 'crm'), heading: 'late crm' });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
    expect(field(el, 'heading').value).toBe('Wiki sign-in');
    expect(field(el, 'heading').readOnly).toBe(true);
    expect(el.textContent).not.toContain('late crm');
  });

  describe('configured fields', () => {
    const CONF: LoginTheme = { ...DEF, configured: { accent: 'IDP_SETTING_ACCENT', logo: 'IDP_SETTINGS_FILE' } };
    const pillOf = (el: HTMLElement, i: number) => el.querySelectorAll('.row:not(.colhead)')[i].querySelector('.lbl .pill')?.textContent?.trim() ?? '';

    it('shows a configured accent locked with its variable, never sends it, and keeps it locked after a save', async () => {
      const { fixture, el, api } = await setup(null, { def: CONF });
      expect(pillOf(el, 3)).toBe('Set by configuration (IDP_SETTING_ACCENT)');
      expect(el.querySelectorAll('.row:not(.colhead)')[3].querySelector('.lbl idp-icon.lock')).toBeTruthy();
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.disabled).toBe(true);
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.value).toBe('#0b5cad');
      expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
      type(el, 'input[id$=wordmark]', 'ACME Corp');
      await save(fixture, el);
      expect(api.patchTheme).toHaveBeenCalledWith(null, { wordmark: 'ACME Corp' });
      // The (stubbed) answer carries configured: the row re-renders locked.
      expect(pillOf(el, 3)).toBe('Set by configuration (IDP_SETTING_ACCENT)');
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.disabled).toBe(true);
    });

    it('shows a configured client heading from the settings file without a control to empty it', async () => {
      const crm: LoginTheme = { ...CRM, configured: { heading: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(client('crm'), { def: DEF, crm });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(pillOf(el, 1)).toBe('Set by the settings file');
      expect(rows(el)[1]).toEqual(['Heading', '']);
      expect(field(el, 'heading').disabled).toBe(true);
      expect(field(el, 'heading').value).toBe('Sign in to Sales CRM');
    });

    it('shows a configured logo without upload or removal', async () => {
      const { fixture, el } = await setup(null, { def: CONF });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(pillOf(el, 4)).toBe('Set by the settings file');
      expect(el.querySelector('img.thumb.logo')).toBeTruthy();
      expect(el.querySelector('input[type=file][aria-label="Upload logo"]')).toBeNull();
      expect(el.querySelector('button[aria-label="Remove logo"]')).toBeNull();
      expect(el.querySelector('input[type=file][aria-label="Upload background"]')).toBeTruthy();
    });

    it('offers no Edit when every field and the override list are configured', async () => {
      const all = Object.fromEntries([...ALL, 'overridable'].map((k) => [k, 'IDP_SETTINGS_FILE']));
      const { el } = await setup(null, { def: { ...DEF, configured: all } });
      expect(button(el, 'Edit')).toBeUndefined();
    });
  });
});
