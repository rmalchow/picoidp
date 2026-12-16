import { HttpErrorResponse } from '@angular/common/http';
import { signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { AdminApi, type ClientObj, type LoginTheme } from './admin-api';
import { Notices } from './notices';
import { ThemeEditor } from './theme-editor';

const empty: LoginTheme = { wordmark: '', heading: '', message: '', accent: '', font: '', corners: '', shadow: '', topbar: '', logo_plate: '', background_preset: '', logo: null, background: null, updated_at: null, configured: {} };
const acmeLogo = { url: '/theme/def/logo?v=1', content_type: 'image/png' };
const crmLogo = { url: '/theme/crm/logo?v=2', content_type: 'image/png' };
const DEF: LoginTheme = { ...empty, wordmark: 'ACME', heading: 'Sign in to ACME', message: 'Use your company account.', accent: '#0b5cad', logo: acmeLogo };
const CRM: LoginTheme = { ...empty, heading: 'Sign in to Sales CRM', logo: crmLogo };

const client = (id: string, client_id = id, permissions = ['read', 'write'], more: Partial<ClientObj> = {}) =>
  ({ id, kind: 'client', name: client_id, client_id, permissions, ...more }) as unknown as ClientObj;
/** A refusal as the admin API answers it. */
const refusal = (status: number, error: string, reason: string, field?: string) => new HttpErrorResponse({ status, error: { error, reason, field } });

function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}

const ALL = ['wordmark', 'heading', 'message', 'accent', 'font', 'corners', 'shadow', 'topbar', 'logo_plate', 'logo', 'background'] as const;

/** The answer GET would give for id: the default's with its override list, a client's with the default's values and its locks. */
function answer(themes: Record<string, LoginTheme>, id: string | null): LoginTheme {
  const def = themes['def'] ?? empty;
  if (id === null) return structuredClone({ overridable: [...ALL], ...def });
  const own = themes[id] ?? empty;
  const { wordmark, heading, message, accent, font, corners, shadow, topbar, logo_plate, background_preset, logo, background } = def;
  return structuredClone({ locked: [], ...own, default: { wordmark, heading, message, accent, font, corners, shadow, topbar, logo_plate, background_preset, logo, background } });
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
    const what = side.querySelector('button[title="Use the default"]') ? 'reset' : side.querySelector('idp-icon.lock') ? 'lock' : side.querySelector('idp-toggle') ? 'toggle' : '';
    return [r.querySelector('.lbl .adm-label')!.textContent!.trim(), what];
  });
const rowOf = (el: HTMLElement, label: string) =>
  [...el.querySelectorAll<HTMLElement>('.kit-row:not(.colhead):not(.pv)')].find((r) => r.querySelector('.lbl .adm-label')!.textContent!.trim() === label)!;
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
      ['Font', ''],
      ['Corners', ''],
      ['Shadow', ''],
      ['Top bar', ''],
      ['Logo plate', ''],
      ['Organisation logo', ''],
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
      ['Font', ''],
      ['Corners', ''],
      ['Shadow', ''],
      ['Top bar', ''],
      ['Logo plate', ''],
      ['Organisation logo', 'reset'],
      ['Background', ''],
    ]);
    expect(field(el, 'heading').readOnly).toBe(false);
  });

  it('shows the built-in values on the default where it sets nothing, and the override column', async () => {
    const { el } = await setup(null, { def: empty });
    expect(field(el, 'heading').value).toBe('');
    expect(field(el, 'heading').placeholder).toBe('Sign in');
    expect(el.querySelector('.colhead')!.textContent).toContain('Clients may override');
    expect(rows(el).map((r) => r[1])).toEqual(Array(11).fill('toggle'));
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

  it('makes an inherited field own with the first change typed into it, starting from the shown value', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(field(el, 'wordmark').value).toBe('ACME');
    type(el, 'input[id$=wordmark]', 'ACME C');
    fixture.detectChanges();
    expect(field(el, 'wordmark').classList).not.toContain('inh');
    expect(field(el, 'wordmark').getAttribute('aria-description')).toBeNull();
    expect(rows(el)[0]).toEqual(['Wordmark', 'reset']);
    type(el, 'input[id$=wordmark]', 'ACME CRM');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { wordmark: 'ACME CRM' });
  });

  it('turns an own value emptied and left back to the inherited look, saved as an empty string', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    type(el, 'input[id$=heading]', '');
    fixture.detectChanges();
    expect(field(el, 'heading').classList).not.toContain('inh'); // still being typed into
    field(el, 'heading').dispatchEvent(new Event('blur'));
    fixture.detectChanges();
    expect(field(el, 'heading').value).toBe('Sign in to ACME');
    expect(field(el, 'heading').classList).toContain('inh');
    expect(rows(el)[1]).toEqual(['Heading', '']);
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { heading: '' });
  });

  it('keeps inherited fields only focused inherited and unsent', async () => {
    const { fixture, el, api } = await setup(client('crm'));
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    for (const k of ['wordmark', 'accent']) {
      field(el, k).dispatchEvent(new Event('focus'));
      field(el, k).dispatchEvent(new Event('blur'));
    }
    type(el, 'textarea[id$=message]', 'Use your CRM account.');
    fixture.detectChanges();
    expect(field(el, 'wordmark').classList).toContain('inh');
    expect(field(el, 'accent').classList).toContain('inh');
    expect(el.querySelector('.swatch')!.classList).toContain('inherit');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { message: 'Use your CRM account.' });
  });

  it('shows a locked field disabled in the inherited look with a lock right of it', async () => {
    const { fixture, el } = await setup(client('crm'), { def: DEF, crm: { ...CRM, accent: '#c2410c', locked: ['accent'] } });
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(rows(el)[3]).toEqual(['Accent', 'lock']);
    const hex = field(el, 'accent');
    expect(hex.disabled).toBe(true);
    expect(hex.value).toBe('#0b5cad');
    expect(hex.classList).toContain('inh');
    expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
    expect(el.querySelector('.swatch')!.classList).toContain('inherit');
    expect(rowOf(el, 'Accent').querySelector('.side idp-icon.lock')).toBeTruthy();
  });

  it('names a kept locked value as having no effect and does not send it with another field', async () => {
    const crm = { ...CRM, locked: ['heading'] } as LoginTheme;
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm });
    expect(field(el, 'heading').value).toBe('Sign in to ACME');
    expect(field(el, 'heading').disabled).toBe(true);
    expect(rowOf(el, 'Heading').querySelector('.kept')!.textContent!.replace(/\s+/g, ' ')).toContain('crm\'s own heading “Sign in to Sales CRM” has no effect');
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    expect(el.querySelector('button[aria-label="Clear crm\'s own heading"]')).toBeTruthy();
    type(el, 'textarea[id$=message]', 'CRM only.');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith('crm', { message: 'CRM only.' });
  });

  it("shows the default's logo over a kept own logo, and clears the kept one only on Save", async () => {
    const crm = { ...CRM, locked: ['logo'] } as LoginTheme;
    const { fixture, el, api } = await setup(client('crm'), { def: DEF, crm });
    expect(el.querySelector('img.thumb.logo')!.getAttribute('src')).toBe(acmeLogo.url);
    expect(rows(el)[9]).toEqual(['Organisation logo', 'lock']);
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

  it('chooses a font, each option drawn in its font; on the default Roboto Condensed is the built-in one', async () => {
    const { fixture, el, api } = await setup(null, { def: empty });
    const opts = [...el.querySelectorAll<HTMLButtonElement>('.fonts button')];
    expect(opts.map((b) => [b.textContent!.trim(), b.getAttribute('aria-checked'), b.disabled])).toEqual([
      ['Roboto Condensed', 'true', true],
      ['Noto Sans', 'false', true],
    ]);
    expect(opts[1].style.fontFamily).toContain('Noto Sans');
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    opts[1].click();
    fixture.detectChanges();
    expect(el.querySelector('idp-theme-preview .frame')!.getAttribute('style')).toContain('font-family: Noto Sans,');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith(null, { font: 'noto-sans' });
  });

  it('offers corners and shadow as levels, the built-in one sent as empty on the default', async () => {
    const { fixture, el, api } = await setup(null, { def: empty });
    const corners = [...el.querySelectorAll<HTMLButtonElement>('[role=radiogroup][aria-label=Corners] button')];
    expect(corners.map((b) => [b.textContent!.trim(), b.getAttribute('aria-checked')])).toEqual([
      ['Square', 'false'], ['Small', 'false'], ['Medium', 'true'], ['Large', 'false'], ['Round', 'false'],
    ]);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    corners[4].click();
    [...el.querySelectorAll<HTMLButtonElement>('[role=radiogroup][aria-label=Shadow] button')][1].click();
    fixture.detectChanges();
    expect(el.querySelector('idp-theme-preview .frame')!.className).toContain('corners-round');
    await save(fixture, el);
    expect(api.patchTheme).toHaveBeenCalledWith(null, { corners: 'round' });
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
    expect(api.patchTheme).toHaveBeenCalledWith(null, { overridable: ['wordmark', 'heading', 'message', 'accent', 'font', 'corners', 'shadow', 'topbar', 'logo_plate', 'background'] });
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

  it('stops at a refused image: the refusal at the image, the typed heading still edited and unsent', async () => {
    const { fixture, el, api } = await setup(null);
    button(el, 'Edit')!.click();
    fixture.detectChanges();
    api.putThemeImage.mockRejectedValueOnce(refusal(422, 'invalid', 'pixels', 'background'));
    await pick(fixture, el, 'Upload background', new File(['x'], 'huge.png', { type: 'image/png' }));
    type(el, 'input[id$=heading]', 'Welcome');
    await save(fixture, el);
    expect(api.putThemeImage).toHaveBeenCalledTimes(1);
    expect(api.patchTheme).not.toHaveBeenCalled();
    expect(rowOf(el, 'Background').querySelector('.kit-field-error')!.textContent).toBe('The image has too many pixels in all.');
    expect(button(el, 'Save')).toBeTruthy();
    expect(field(el, 'heading').value).toBe('Welcome');
    expect(field(el, 'heading').readOnly).toBe(false);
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
    for (const k of ['wordmark', 'heading', 'message', 'accent']) expect(field(el, k).readOnly).toBe(true);
    expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
    for (const s of el.querySelectorAll<HTMLInputElement>('input[role=switch]')) expect(s.disabled).toBe(true);
    for (const f of el.querySelectorAll<HTMLInputElement>('input[type=file]')) expect(f.disabled).toBe(true);
    patch.resolve({ ...answer({ def: DEF }, null), wordmark: 'ACME Corp' });
    await settle(fixture);
    expect(button(el, 'Edit')).toBeTruthy();
  });

  describe('client band in the preview', () => {
    it("shows a client's logo and name above the heading", async () => {
      const { el } = await setup(client('crm', 'crm', ['read', 'write'], { display_name: 'Sales CRM', logo_url: '/logos/odoo.svg' }));
      const band = el.querySelector('idp-theme-preview .kit-card > .band')!;
      expect(band.querySelector('img')!.getAttribute('src')).toBe('/logos/odoo.svg');
      expect(band.querySelector('.name')!.textContent).toBe('Sales CRM');
      expect(band.nextElementSibling!.classList).toContain('heading');
    });

    it('shows the generic disc for a client without logo', async () => {
      const { el } = await setup(client('crm', 'crm', ['read', 'write'], { display_name: 'Sales CRM', logo_url: null }));
      const band = el.querySelector('idp-theme-preview .band')!;
      expect(band.querySelector('idp-app-logo')!.classList).toContain('none');
      expect(band.querySelector('img')).toBeNull();
      expect(band.querySelector('idp-icon')).toBeTruthy();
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
      expect(pillOf(el, 3)).toBe('Set by configuration');
      expect(el.querySelectorAll('.kit-row:not(.colhead)')[3].querySelector('.lbl idp-icon.lock')).toBeTruthy();
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.disabled).toBe(true);
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.value).toBe('#0b5cad');
      expect(el.querySelector<HTMLButtonElement>('.swatch')!.disabled).toBe(true);
      type(el, 'input[id$=wordmark]', 'ACME Corp');
      await save(fixture, el);
      expect(api.patchTheme).toHaveBeenCalledWith(null, { wordmark: 'ACME Corp' });
      // The (stubbed) answer carries configured: the row re-renders locked.
      expect(pillOf(el, 3)).toBe('Set by configuration');
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(el.querySelector<HTMLInputElement>('input[aria-label="Accent hex"]')!.disabled).toBe(true);
    });

    it('shows a configured client heading from the settings file without a control to empty it', async () => {
      const crm: LoginTheme = { ...CRM, configured: { heading: 'IDP_SETTINGS_FILE' } };
      const { fixture, el } = await setup(client('crm'), { def: DEF, crm });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(pillOf(el, 1)).toBe('Set by configuration');
      expect(rows(el)[1]).toEqual(['Heading', '']);
      expect(field(el, 'heading').disabled).toBe(true);
      expect(field(el, 'heading').value).toBe('Sign in to Sales CRM');
    });

    it('shows a configured logo without upload or removal', async () => {
      const { fixture, el } = await setup(null, { def: CONF });
      button(el, 'Edit')!.click();
      fixture.detectChanges();
      expect(pillOf(el, 9)).toBe('Set by configuration');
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
