import { HttpErrorResponse } from '@angular/common/http';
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

async function setup(c: ClientObj | null, themes: Record<string, LoginTheme> = { def: DEF, crm: CRM }, editable = true) {
  const api = {
    session: signal(null),
    theme: vi.fn(async (id: string | null) => structuredClone(themes[id ?? 'def'] ?? empty)),
    patchTheme: vi.fn(async (id: string | null, body: Partial<LoginTheme>) => ({ ...(themes[id ?? 'def'] ?? empty), ...body })),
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
const rows = (el: HTMLElement) =>
  [...el.querySelectorAll('.row')].map((r) => [r.querySelector('.lbl')!.textContent!.trim(), r.querySelector('.tag')!.textContent!.trim()]);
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
  it('keeps labels, tags and order when editing; tags the default\'s values and the built-in ones', async () => {
    const { fixture, el } = await setup(client('crm'));
    const before = rows(el);
    expect(before).toEqual([
      ['Wordmark', 'Default'],
      ['Heading', ''],
      ['Message', 'Default'],
      ['Accent', 'Default'],
      ['Logo', ''],
      ['Background', 'Built-in'],
    ]);
    expect(el.textContent).toContain('ACME');
    expect(switchOf(el, 'Own wordmark').checked).toBe(false);
    expect(switchOf(el, 'Own heading').checked).toBe(true);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(rows(el)).toEqual(before);
    expect(switchOf(el, 'Own heading').disabled).toBe(false);
  });

  it('shows the built-in values on the default where it sets nothing', async () => {
    const { el } = await setup(null, { def: empty });
    expect(rows(el)[1]).toEqual(['Heading', 'Built-in']);
    expect(el.querySelectorAll('.row')[1].textContent).toContain('Sign in');
    expect(el.querySelector('input[role=switch]')).toBeNull();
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

  it("switching a client's heading off sends an empty string; switching the accent on starts from the default", async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    switchOf(el, 'Own accent').click();
    fixture.detectChanges();
    expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.value).toBe('#0b5cad');
    type(el, 'input[aria-label="Accent hex"]', ' #C2410C ');
    switchOf(el, 'Own heading').click();
    fixture.detectChanges();
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { heading: '', accent: '#c2410c' });
  });

  it('shows the accent refusal at the accent, with its ratio, and stays in edit', async () => {
    const { fixture, el, api } = await setup(null);
    const message = 'white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed';
    api.patchTheme.mockRejectedValueOnce(new HttpErrorResponse({ status: 422, error: { error: 'invalid', message, field: 'accent' } }));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[aria-label="Accent hex"]', '#f59e0b');
    await save(fixture, el);
    const hex = el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!;
    expect(hex.getAttribute('aria-invalid')).toBe('true');
    expect(hex.closest('.val')!.querySelector('.kit-field-error')!.textContent).toBe(message);
    expect(button(el, 'Save')).toBeTruthy();
  });

  it('uploads at once during an edit, keeps the typed heading, and takes only the images from the answer', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    const bg = { url: '/theme/crm/background?v=9', content_type: 'image/jpeg' };
    const answer = deferred<LoginTheme>();
    api.putThemeImage.mockReturnValueOnce(answer.promise);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=heading]', 'CRM sign-in');
    const file = new File(['x'], 'bg.jpg', { type: 'image/jpeg' });
    await pick(fixture, el, 'Upload background', file);
    expect(api.putThemeImage).toHaveBeenCalledWith('crm', 'background', file);
    expect(button(el, 'Save')!.disabled).toBe(true); // one write at a time
    // Someone else saved a wordmark meanwhile: the image answer carries it, the editor does not take it.
    answer.resolve({ ...CRM, wordmark: 'Other', background: bg, updated_at: '2026-12-04T10:00:00Z' });
    await settle(fixture);
    expect(el.querySelector<HTMLImageElement>('img.thumb.background')!.getAttribute('src')).toBe(bg.url);
    expect(el.querySelector<HTMLInputElement>('input[id$=heading]')!.value).toBe('CRM sign-in');
    expect(el.querySelector('.preview, idp-theme-preview .heading')!.textContent).toBe('CRM sign-in');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { heading: 'CRM sign-in' });
  });

  it('does not send a file of another type', async () => {
    const { fixture, el, api } = await setup(null);
    await pick(fixture, el, 'Upload logo', new File(['x'], 'a.gif', { type: 'image/gif' }));
    expect(api.putThemeImage).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Choose a PNG, JPEG or WebP image.');
  });

  it('removes an image only after confirmation', async () => {
    const { fixture, el, api } = await setup(null);
    api.deleteThemeImage.mockResolvedValueOnce({ ...DEF, logo: null });
    el.querySelector<HTMLButtonElement>('button[aria-label="Remove logo"]')!.click();
    fixture.detectChanges();
    expect(api.deleteThemeImage).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Remove the logo?');
    button(el, 'Remove')!.click();
    await settle(fixture);
    expect(api.deleteThemeImage).toHaveBeenCalledWith(null, 'logo');
    expect(rows(el)[4]).toEqual(['Logo', 'Built-in']);
  });

  it('is read-only without write', async () => {
    const { el } = await setup(client('crm', 'crm', ['read']), undefined, false);
    expect(button(el, 'Edit')).toBeUndefined();
    expect(el.querySelector('input[type=file]')).toBeNull();
    expect(el.querySelector('button[aria-label^="Remove"]')).toBeNull();
    expect(switchOf(el, 'Own heading').disabled).toBe(true);
    expect(switchOf(el, 'Own heading').checked).toBe(true);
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
    api.theme.mockImplementationOnce(async () => structuredClone(DEF)).mockImplementationOnce(() => late.promise);
    // crm again, slowly; then wiki before that answer arrives.
    fixture.componentRef.setInput('client', client('crm2', 'crm'));
    fixture.detectChanges();
    fixture.componentRef.setInput('client', client('wiki'));
    await settle(fixture);
    late.resolve({ ...CRM, heading: 'late crm' });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
    expect(el.querySelector('input[id$=heading]')).toBeNull();
    expect(el.textContent).toContain('Wiki sign-in');
    expect(el.textContent).not.toContain('late crm');
    expect(el.textContent).not.toContain('typed for crm');
  });

  describe('configured fields', () => {
    const CONF: LoginTheme = { ...DEF, configured: { accent: 'IDP_SETTING_ACCENT', logo: 'IDP_SETTINGS_FILE' } };

    it('shows a configured accent locked with its variable, never sends it, and keeps it locked after a save', async () => {
      const { fixture, el, api } = await setup(null, { def: CONF });
      expect(rows(el)[3]).toEqual(['Accent', 'Set by configuration (IDP_SETTING_ACCENT)']);
      expect(el.querySelectorAll('.row')[3].querySelector('.tag idp-icon.lock')).toBeTruthy();
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector('input[aria-label="Accent hex"]')).toBeNull();
      expect(el.querySelector('input[type=color]')).toBeNull();
      expect(el.querySelectorAll('.row')[3].textContent).toContain('#0b5cad');
      type(el, 'input[id$=wordmark]', 'ACME Corp');
      await save(fixture, el);
      expect(api.patchTheme).toHaveBeenCalledWith(null, { wordmark: 'ACME Corp' });
      // The (stubbed) answer carries configured: the row re-renders locked.
      expect(rows(el)[3]).toEqual(['Accent', 'Set by configuration (IDP_SETTING_ACCENT)']);
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector('input[aria-label="Accent hex"]')).toBeNull();
    });

    it('shows a configured client heading from the settings file without its toggle', async () => {
      const crm: LoginTheme = { ...CRM, configured: { heading: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(client('crm'), { def: DEF, crm });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(rows(el)[1]).toEqual(['Heading', 'Set by the settings file']);
      expect(switchOf(el, 'Own heading')).toBeNull();
      expect(switchOf(el, 'Own wordmark')).toBeTruthy();
      expect(el.querySelector('input[id$=heading]')).toBeNull();
      expect(el.querySelectorAll('.row')[1].textContent).toContain('Sign in to Sales CRM');
    });

    it('shows a configured logo without upload or removal', async () => {
      const { el } = await setup(null, { def: CONF });
      expect(rows(el)[4]).toEqual(['Logo', 'Set by the settings file']);
      expect(el.querySelector('img.thumb.logo')).toBeTruthy();
      expect(el.querySelector('input[type=file][aria-label="Upload logo"]')).toBeNull();
      expect(el.querySelector('button[aria-label="Remove logo"]')).toBeNull();
      expect(el.querySelector('input[type=file][aria-label="Upload background"]')).toBeTruthy();
    });

    it('offers no Edit when every text and the accent are configured', async () => {
      const all = { wordmark: 'IDP_SETTINGS_FILE', heading: 'IDP_SETTINGS_FILE', message: 'IDP_SETTINGS_FILE', accent: 'IDP_SETTING_ACCENT' };
      const { el } = await setup(null, { def: { ...DEF, configured: all } });
      expect(button(el, 'Edit')).toBeUndefined();
      expect(el.querySelector('input[type=file][aria-label="Upload logo"]')).toBeTruthy();
    });
  });
});
