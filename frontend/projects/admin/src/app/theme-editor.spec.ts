import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type LoginTheme } from './admin-api';
import { Notices } from './notices';
import { ThemeEditor } from './theme-editor';

const empty: LoginTheme = { wordmark: '', accent: '', topbar: '', background_preset: '', logo: null, background: null, updated_at: null, configured: {} };
const acmeLogo = { url: '/theme/def/logo?v=1', content_type: 'image/png' };
const crmLogo = { url: '/theme/crm/logo?v=2', content_type: 'image/png' };
const DEF: LoginTheme = { ...empty, wordmark: 'ACME', accent: '#0b5cad', logo: acmeLogo };
const CRM: LoginTheme = { ...empty, logo: crmLogo };

const client = (id: string, client_id = id, permissions = ['read', 'write'], more: Partial<ClientObj> = {}) =>
  ({ id, kind: 'client', name: client_id, client_id, permissions, ...more }) as unknown as ClientObj;
/** A refusal as the admin API answers it. */
const refusal = (status: number, error: string, reason: string, field?: string) => new HttpErrorResponse({ status, error: { error, reason, field } });

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

const ALL = ['wordmark', 'accent', 'topbar', 'logo', 'background'] as const;

/** The answer GET would give for id: the default's with its override list, a client's with the default's values and its locks. */
function answer(themes: Record<string, LoginTheme>, id: string | null): LoginTheme {
  const def = themes['def'] ?? empty;
  if (id === null) return structuredClone({ overridable: [...ALL], ...def });
  const own = themes[id] ?? empty;
  const { wordmark, accent, topbar, background_preset, logo, background } = def;
  return structuredClone({ locked: [], ...own, default: { wordmark, accent, topbar, background_preset, logo, background } });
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
  [...el.querySelectorAll('.kit-row:not(.colhead):not(.pv)')].map((r) => {
    const side = r.querySelector('.side')!;
    const what = side.querySelector('button[title="Use the default"]') ? 'reset' : side.querySelector('kit-icon.lock') ? 'lock' : side.querySelector('kit-toggle') ? 'toggle' : '';
    return [r.querySelector('.lbl .kit-label')!.textContent!.trim(), what];
  });
const rowOf = (el: HTMLElement, label: string) =>
  [...el.querySelectorAll<HTMLElement>('.kit-row:not(.colhead):not(.pv)')].find((r) => r.querySelector('.lbl .kit-label')!.textContent!.trim() === label)!;
const field = (el: HTMLElement, k: string) => el.querySelector<HTMLInputElement>(`input[id$="-${k}"]`)!;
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
      ['Accent', ''],
      ['Top bar', ''],
      ['Organisation logo', ''],
      ['Background', ''],
    ]);
    expect(field(el, 'wordmark').value).toBe('ACME');
    expect(field(el, 'wordmark').classList).toContain('inh');
    expect(field(el, 'wordmark').getAttribute('aria-description')).toBe('Follows the default');
    expect(field(el, 'wordmark').readOnly).toBe(true);
    expect(field(el, 'accent').value).toBe('#0b5cad');
    expect(el.querySelector('.swatch')!.classList).toContain('inherit');
    expect(el.querySelector('input[role=switch]')).toBeNull();
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(rows(el)).toEqual([
      ['Wordmark', ''],
      ['Accent', ''],
      ['Top bar', ''],
      ['Organisation logo', 'reset'],
      ['Background', ''],
    ]);
    expect(field(el, 'wordmark').readOnly).toBe(false);
  });

  it('shows the built-in values on the default where it sets nothing, and the override column', async () => {
    const { el } = await setup(null, { def: empty });
    expect(field(el, 'wordmark').value).toBe('');
    expect(field(el, 'wordmark').placeholder).toBe('PicoIDP');
    expect(el.querySelector('.colhead')!.textContent).toContain('Clients may override');
    expect(rows(el).map((r) => r[1])).toEqual(Array(5).fill('toggle'));
    expect(switchOf(el, 'Clients may override the organisation logo').checked).toBe(true);
    expect(switchOf(el, 'Clients may override the organisation logo').disabled).toBe(true);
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

  it("resetting a client's wordmark sends an empty string; a typed accent becomes its own", async () => {
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: { ...CRM, wordmark: 'Sales CRM' } });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.value).toBe('#0b5cad');
    type(el, 'input[aria-label="Accent hex"]', ' #C2410C ');
    el.querySelector<HTMLButtonElement>('button[aria-label="Use the default wordmark"]')!.click();
    fixture.detectChanges();
    expect(field(el, 'wordmark').value).toBe('ACME');
    expect(field(el, 'wordmark').classList).toContain('inh');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { wordmark: '', accent: '#c2410c' });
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
    type(el, 'input[id$=wordmark]', 'CRM sign-in');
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
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { wordmark: 'CRM sign-in' });
  });

  it('refuses a file of another type at once', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    await pick(fixture, el, 'Upload organisation logo', new File(['x'], 'a.gif', { type: 'image/gif' }));
    expect(api.putThemeImage).not.toHaveBeenCalled();
    expect(el.textContent).toContain('Choose a PNG, JPEG or WebP image.');
  });

  it('removes an image on the default only on Save', async () => {
    const { fixture, el, api } = await setup(null);
    expect(el.querySelector('button[aria-label="Remove organisation logo"]')).toBeNull();
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    api.deleteThemeImage.mockResolvedValueOnce({ ...answer({ def: DEF }, null), logo: null });
    el.querySelector<HTMLButtonElement>('button[aria-label="Remove organisation logo"]')!.click();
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
    expect(field(el, 'wordmark').readOnly).toBe(true);
    expect(field(el, 'wordmark').value).toBe('ACME');
  });

  it('previews the typed wordmark before saving', async () => {
    const { fixture, el } = await setup(client('crm'));
    expect(el.querySelector('idp-theme-preview .wordmark')!.textContent).toBe('ACME');
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=wordmark]', 'CRM sign-in');
    fixture.detectChanges();
    expect(el.querySelector('idp-theme-preview .wordmark')!.textContent).toBe('CRM sign-in');
  });

  it('resets on another client and drops the late answer for the previous one', async () => {
    const wiki: LoginTheme = { ...empty, wordmark: 'Wiki' };
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: CRM, wiki });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=wordmark]', 'typed for crm');
    const late = deferred<LoginTheme>();
    api.theme.mockImplementationOnce(() => late.promise);
    // crm again, slowly; then wiki before that answer arrives.
    fixture.componentRef.setInput('client', client('crm2', 'crm'));
    fixture.detectChanges();
    fixture.componentRef.setInput('client', client('wiki'));
    await settle(fixture);
    late.resolve({ ...answer({ def: DEF, crm: CRM }, 'crm'), wordmark: 'late crm' });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
    expect(field(el, 'wordmark').value).toBe('Wiki');
    expect(field(el, 'wordmark').readOnly).toBe(true);
    expect(el.textContent).not.toContain('late crm');
  });

  it('makes an inherited field own with the first change typed into it, starting from the shown value', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(field(el, 'accent').value).toBe('#0b5cad');
    type(el, 'input[id$=accent]', '#0b5cae');
    fixture.detectChanges();
    expect(field(el, 'accent').classList).not.toContain('inh');
    expect(field(el, 'accent').getAttribute('aria-description')).toBeNull();
    expect(rows(el)[1]).toEqual(['Accent', 'reset']);
    type(el, 'input[id$=accent]', '#c2410c');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { accent: '#c2410c' });
  });

  it('turns an own value emptied and left back to the inherited look, saved as an empty string', async () => {
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: { ...CRM, wordmark: 'Sales CRM' } });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=wordmark]', '');
    fixture.detectChanges();
    expect(field(el, 'wordmark').classList).not.toContain('inh'); // still being typed into
    field(el, 'wordmark').dispatchEvent(new Event('blur'));
    fixture.detectChanges();
    expect(field(el, 'wordmark').value).toBe('ACME');
    expect(field(el, 'wordmark').classList).toContain('inh');
    expect(rows(el)[0]).toEqual(['Wordmark', '']);
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { wordmark: '' });
  });

  it('keeps inherited fields only focused inherited and unsent', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    for (const k of ['wordmark', 'accent']) {
      field(el, k).dispatchEvent(new Event('focus'));
      field(el, k).dispatchEvent(new Event('blur'));
    }
    el.querySelectorAll<HTMLButtonElement>('.tiles button')[3].click();
    fixture.detectChanges();
    expect(field(el, 'wordmark').classList).toContain('inh');
    expect(field(el, 'accent').classList).toContain('inh');
    expect(el.querySelector('.swatch')!.classList).toContain('inherit');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { background_preset: 'dots' });
  });

  it('shows a locked field disabled in the inherited look with a lock right of it', async () => {
    const { fixture, el } = await setup(client('crm'), { def: DEF, crm: { ...CRM, accent: '#c2410c', locked: ['accent'] } });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(rows(el)[1]).toEqual(['Accent', 'lock']);
    const hex = field(el, 'accent');
    expect(hex.disabled).toBe(true);
    expect(hex.value).toBe('#0b5cad');
    expect(hex.classList).toContain('inh');
    expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
    expect(el.querySelector('.swatch')!.classList).toContain('inherit');
    expect(rowOf(el, 'Accent').querySelector('.side kit-icon.lock')).toBeTruthy();
  });

  it('names a kept locked value as having no effect and does not send it with another field', async () => {
    const crm = { ...CRM, wordmark: 'Sales CRM', locked: ['wordmark'] } as LoginTheme;
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm });
    expect(field(el, 'wordmark').value).toBe('ACME');
    expect(field(el, 'wordmark').disabled).toBe(true);
    expect(rowOf(el, 'Wordmark').querySelector('.kept')!.textContent!.replace(/\s+/g, ' ')).toContain('crm\'s own wordmark “Sales CRM” has no effect');
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(el.querySelector('button[aria-label="Clear crm\'s own wordmark"]')).toBeTruthy();
    type(el, 'input[id$=accent]', '#f59e0b');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { accent: '#f59e0b' });
  });

  it("shows the default's logo over a kept own logo, and clears the kept one only on Save", async () => {
    const crm = { ...CRM, locked: ['logo'] } as LoginTheme;
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm });
    expect(el.querySelector('img.thumb.logo')!.getAttribute('src')).toBe(acmeLogo.url);
    expect(rows(el)[3]).toEqual(['Organisation logo', 'lock']);
    expect(rowOf(el, 'Organisation logo').querySelector('.kept')!.textContent).toContain('crm\'s own organisation logo has no effect');
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(el.querySelector('input[type=file][aria-label="Upload organisation logo"]')).toBeNull();
    api.deleteThemeImage.mockResolvedValueOnce({ ...answer({ def: DEF, crm }, 'crm'), logo: null });
    el.querySelector<HTMLButtonElement>('button[aria-label="Clear crm\'s own organisation logo"]')!.click();
    fixture.detectChanges();
    expect(api.deleteThemeImage).not.toHaveBeenCalled();
    expect(rowOf(el, 'Organisation logo').querySelector('.kept')).toBeNull();
    await save(fixture, el);
    expect(api.deleteThemeImage).toHaveBeenCalledWith('crm', 'logo');
    expect(api.patchTheme).not.toHaveBeenCalled();
  });

  it('chooses a background preset in place of an image, and an image in place of a preset', async () => {
    const img = { url: '/theme/crm/background?v=3', content_type: 'image/jpeg' };
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm: { ...CRM, background: img } });
    api.deleteThemeImage.mockResolvedValueOnce({ ...answer({ def: DEF, crm: CRM }, 'crm'), background: null });
    const tiles = () => [...el.querySelectorAll<HTMLButtonElement>('.tiles button')];
    expect(tiles().map((b) => b.getAttribute('aria-checked'))).toEqual(['false', 'false', 'false', 'false', 'false', 'false', 'false']);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    tiles()[3].click();
    fixture.detectChanges();
    expect(tiles()[3].getAttribute('aria-checked')).toBe('true');
    expect(el.querySelector('idp-theme-preview .page')!.className).toContain('bg-dots');
    await save(fixture, el);
    expect(api.deleteThemeImage).toHaveBeenCalledWith('crm', 'background');
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { background_preset: 'dots' });
  });

  it('sends the override list alone when a toggle is switched off', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    const logo = switchOf(el, 'Clients may override the organisation logo');
    expect(logo.disabled).toBe(false);
    logo.checked = false;
    logo.dispatchEvent(new Event('change'));
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith(null, { overridable: ['wordmark', 'accent', 'topbar', 'background'] });
  });

  it('sends nothing when a picked image is cancelled, and shows the previous one', async () => {
    const bg = { url: '/theme/def/background?v=4', content_type: 'image/jpeg' };
    const { fixture, el, api } = await setup(null, { def: { ...DEF, background: bg } });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    await pick(fixture, el, 'Upload background', new File(['x'], 'bg.jpg', { type: 'image/jpeg' }));
    expect(el.querySelector('img.thumb.background')!.getAttribute('src')).not.toBe(bg.url);
    button(el, 'Cancel')!.click();
    fixture.detectChanges();
    expect(el.querySelector('img.thumb.background')!.getAttribute('src')).toBe(bg.url);
    expect(api.putThemeImage).not.toHaveBeenCalled();
    expect(api.deleteThemeImage).not.toHaveBeenCalled();
    expect(api.patchTheme).not.toHaveBeenCalled();
  });

  it('refuses a too large image at once', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    await pick(fixture, el, 'Upload background', new File([new Uint8Array(3 << 20)], 'big.jpg', { type: 'image/jpeg' }));
    expect(rowOf(el, 'Background').querySelector('.kit-field-error')!.textContent).toBe('The image must be at most 2 MiB.');
    expect(el.querySelector('img.thumb.background')).toBeNull();
    await save(fixture, el);
    expect(api.putThemeImage).not.toHaveBeenCalled();
    expect(api.patchTheme).not.toHaveBeenCalled();
  });

  it('stops at a refused image: the refusal at the image, the typed wordmark still edited and unsent', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    api.putThemeImage.mockRejectedValueOnce(refusal(422, 'invalid', 'pixels', 'background'));
    await pick(fixture, el, 'Upload background', new File(['x'], 'huge.png', { type: 'image/png' }));
    type(el, 'input[id$=wordmark]', 'Welcome');
    await save(fixture, el);
    expect(api.putThemeImage).toHaveBeenCalledTimes(1);
    expect(api.patchTheme).not.toHaveBeenCalled();
    expect(rowOf(el, 'Background').querySelector('.kit-field-error')!.textContent).toBe('The image has too many pixels in all.');
    expect(button(el, 'Save')).toBeTruthy();
    expect(field(el, 'wordmark').value).toBe('Welcome');
    expect(field(el, 'wordmark').readOnly).toBe(false);
  });

  it('keeps what a partial save stored when the edit is then cancelled', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    const newLogo = { url: '/theme/crm/logo?v=3', content_type: 'image/png' };
    api.putThemeImage
      .mockResolvedValueOnce({ ...answer({ def: DEF, crm: CRM }, 'crm'), logo: newLogo })
      .mockRejectedValueOnce(refusal(422, 'invalid', 'not_an_image', 'background'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    await pick(fixture, el, 'Upload organisation logo', new File(['x'], 'logo.png', { type: 'image/png' }));
    await pick(fixture, el, 'Upload background', new File(['x'], 'bg.png', { type: 'image/png' }));
    await save(fixture, el);
    expect(api.putThemeImage).toHaveBeenCalledTimes(2);
    expect(TestBed.inject(Notices).message()).toBe("Saved crm's organisation logo; the background was refused.");
    expect(rowOf(el, 'Background').querySelector('.kit-field-error')!.textContent).toBe('This file is not an image.');
    button(el, 'Cancel')!.click();
    fixture.detectChanges();
    expect(el.querySelector('img.thumb.logo')!.getAttribute('src')).toBe(newLogo.url);
    expect(el.querySelector('img.thumb.background')).toBeNull();
    expect(api.putThemeImage).toHaveBeenCalledTimes(2);
    expect(api.patchTheme).not.toHaveBeenCalled();
  });

  it('accepts no change while a save runs', async () => {
    const { fixture, el, api } = await setup(null);
    const patch = deferred<LoginTheme>();
    api.patchTheme.mockReturnValueOnce(patch.promise);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=wordmark]', 'ACME Corp');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledTimes(1);
    for (const k of ['wordmark', 'accent']) expect(field(el, k).readOnly).toBe(true);
    expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
    for (const s of el.querySelectorAll<HTMLInputElement>('input[role=switch]')) expect(s.disabled).toBe(true);
    for (const f of el.querySelectorAll<HTMLInputElement>('input[type=file]')) expect(f.disabled).toBe(true);
    patch.resolve({ ...answer({ def: DEF }, null), wordmark: 'ACME Corp' });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
  });

  describe('client band in the preview', () => {
    it("shows a client's logo and name at the top of the card", async () => {
      const { el } = await setup(client('crm', 'crm', ['read', 'write'], { display_name: 'Sales CRM', logo_url: '/logos/odoo.svg' }));
      const band = el.querySelector('idp-theme-preview .card > .band')!;
      expect(band.querySelector('img')!.getAttribute('src')).toBe('/logos/odoo.svg');
      expect(band.querySelector('.name')!.textContent).toBe('Sales CRM');
      expect(band.nextElementSibling!.classList).toContain('field');
    });

    it('shows the generic disc for a client without logo', async () => {
      const { el } = await setup(client('crm', 'crm', ['read', 'write'], { display_name: 'Sales CRM', logo_url: null }));
      const band = el.querySelector('idp-theme-preview .band')!;
      expect(band.querySelector('kit-app-logo')!.classList).toContain('none');
      expect(band.querySelector('img')).toBeNull();
      // The disc is AppLogo's inline application icon (shared-ui/angular/app-logo.ts), not a kit-icon.
      expect(band.querySelector('kit-app-logo svg')).toBeTruthy();
    });

    it("shows none in the default's preview", async () => {
      const { el } = await setup(null);
      expect(el.querySelector('idp-theme-preview')).toBeTruthy();
      expect(el.querySelector('idp-theme-preview .band')).toBeNull();
    });
  });

  describe('configured fields', () => {
    const CONF: LoginTheme = { ...DEF, configured: { accent: 'IDP_SETTING_ACCENT', logo: 'IDP_SETTINGS_FILE' } };
    const pillOf = (el: HTMLElement, i: number) => el.querySelectorAll('.kit-row:not(.colhead)')[i].querySelector('.lbl .kit-pill')?.textContent?.trim() ?? '';

    it('shows a configured accent locked with its variable, never sends it, and keeps it locked after a save', async () => {
      const { fixture, el, api } = await setup(null, { def: CONF });
      expect(pillOf(el, 1)).toBe('Set by configuration');
      expect(el.querySelectorAll('.kit-row:not(.colhead)')[1].querySelector('.lbl kit-icon.lock')).toBeTruthy();
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.disabled).toBe(true);
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.value).toBe('#0b5cad');
      expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
      type(el, 'input[id$=wordmark]', 'ACME Corp');
      await save(fixture, el);
      expect(api.patchTheme).toHaveBeenCalledWith(null, { wordmark: 'ACME Corp' });
      // The (stubbed) answer carries configured: the row re-renders locked.
      expect(pillOf(el, 1)).toBe('Set by configuration');
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.disabled).toBe(true);
    });

    it('shows a configured client wordmark from the settings file without a control to empty it', async () => {
      const crm: LoginTheme = { ...CRM, wordmark: 'Sales CRM', configured: { wordmark: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(client('crm'), { def: DEF, crm });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(pillOf(el, 0)).toBe('Set by configuration');
      expect(rows(el)[0]).toEqual(['Wordmark', '']);
      expect(field(el, 'wordmark').disabled).toBe(true);
      expect(field(el, 'wordmark').value).toBe('Sales CRM');
    });

    it('shows a configured logo without upload or removal', async () => {
      const { fixture, el } = await setup(null, { def: CONF });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(pillOf(el, 3)).toBe('Set by configuration');
      expect(el.querySelector('img.thumb.logo')).toBeTruthy();
      expect(el.querySelector('input[type=file][aria-label="Upload organisation logo"]')).toBeNull();
      expect(el.querySelector('button[aria-label="Remove organisation logo"]')).toBeNull();
      expect(el.querySelector('input[type=file][aria-label="Upload background"]')).toBeTruthy();
    });

    it('offers no Edit when every field and the override list are configured', async () => {
      const all = Object.fromEntries([...ALL, 'overridable'].map((k) => [k, 'IDP_SETTINGS_FILE']));
      const { el } = await setup(null, { def: { ...DEF, configured: all } });
      expect(button(el, 'Edit')).toBeUndefined();
    });
  });
});
