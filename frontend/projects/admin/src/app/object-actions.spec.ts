import { HttpErrorResponse } from '@angular/common/http';
import { CUSTOM_ELEMENTS_SCHEMA, signal } from '@angular/core';
import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { RouterLink, provideRouter } from '@angular/router';
import { Avatar, Icon } from '@idp/shared';
import { AdminApi, type DirObject, type UserObj } from './admin-api';
import { AttrForm } from './attr-form';
import { Notices } from './notices';
import { ObjectActions } from './object-actions';
import { ObjectPane } from './object-pane';
import { PageHead } from '@shared-ui';
import { T } from './i18n';
import { UserAttrs } from './user-attrs';

const NINA = {
  id: 'n', kind: 'user', name: 'nina', email: 'nina@example.org', display_name: '', folder_id: 'f', path: [],
  enabled: true, active: false, approved_at: null, expires_at: null, second_factor: false, factors: { totp: false, passkeys: 0 }, permissions: ['read', 'write'],
} as unknown as UserObj;
const APPROVED = { ...NINA, active: true, approved_at: '2026-12-04T10:00:00Z' } as UserObj;

function mockApi(obj: DirObject) {
  return {
    session: signal(null),
    viewing: signal(null),
    object: vi.fn(async () => structuredClone(obj)),
    holdsAclAnywhere: vi.fn(async () => false),
    approve: vi.fn(async () => structuredClone(APPROVED)),
    patch: vi.fn(),
  };
}

async function settle(fixture: ComponentFixture<unknown>) {
  fixture.detectChanges();
  await fixture.whenStable();
  await new Promise((r) => setTimeout(r));
  fixture.detectChanges();
}

const button = (el: HTMLElement, text: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent!.trim() === text);

/**
 * The object pane with only its head: the sections are other specs' business. `withUser`: also a
 * user's attribute form, which carries Approve… in its header (the user's other sections left out).
 */
async function pane(obj: DirObject, withUser = false) {
  const api = mockApi(obj);
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: api }] });
  const imports = [Avatar, Icon, ObjectActions, PageHead, RouterLink, T, ...(withUser ? [UserAttrs] : [])];
  TestBed.overrideComponent(ObjectPane, { set: { imports, schemas: [CUSTOM_ELEMENTS_SCHEMA] } });
  if (withUser) TestBed.overrideComponent(UserAttrs, { set: { imports: [AttrForm, Icon, T], schemas: [CUSTOM_ELEMENTS_SCHEMA] } });
  const fixture = TestBed.createComponent(ObjectPane);
  fixture.componentRef.setInput('id', obj.id);
  await settle(fixture);
  return { fixture, el: fixture.nativeElement as HTMLElement, api, notices: TestBed.inject(Notices) };
}

describe('Approve', () => {
  it('asks, sends, updates the object and says so', async () => {
    const { fixture, el, api, notices } = await pane(NINA, true);
    expect(el.querySelector('.kit-page-heading')!.textContent).toContain('Awaiting approval');
    button(el, 'Approve…')!.click();
    fixture.detectChanges();
    expect(el.querySelector('[role=dialog]')!.textContent!.replace(/\s+/g, ' ')).toContain(
      'Approve nina (nina@example.org)? They can then sign in to every application that admits their folder.',
    );
    expect(api.approve).not.toHaveBeenCalled();
    button(el, 'Approve')!.click();
    await settle(fixture);
    expect(api.approve).toHaveBeenCalledWith('n');
    expect(notices.message()).toBe('Approved nina. They have been sent an email.');
    expect(el.querySelector('[role=dialog]')).toBeNull();
    expect(button(el, 'Approve…')).toBeUndefined();
    expect(el.querySelector('.kit-page-heading')!.textContent).not.toContain('Awaiting approval');
    // Approve… went with the approval: the focus lands on the ⋯ button, not on the page.
    expect(document.activeElement).toBe(el.querySelector('.idp-pop > .kit-btn.icon'));
  });

  it('leaves out the mail when the approved user is not active', async () => {
    const { fixture, el, api, notices } = await pane(NINA, true);
    api.approve.mockResolvedValueOnce({ ...APPROVED, enabled: false, active: false });
    button(el, 'Approve…')!.click();
    fixture.detectChanges();
    button(el, 'Approve')!.click();
    await settle(fixture);
    expect(notices.message()).toBe('Approved nina.');
  });

  it('reloads on 409: approved meanwhile', async () => {
    const { fixture, el, api, notices } = await pane(NINA, true);
    api.approve.mockRejectedValueOnce(new HttpErrorResponse({ status: 409, error: { error: 'not_awaiting', message: 'not awaiting approval' } }));
    api.object.mockResolvedValueOnce(structuredClone(APPROVED));
    button(el, 'Approve…')!.click();
    fixture.detectChanges();
    button(el, 'Approve')!.click();
    await settle(fixture);
    expect(api.object).toHaveBeenCalledTimes(2);
    expect(notices.message()).toBe('nina is no longer awaiting approval.');
    expect(button(el, 'Approve…')).toBeUndefined();
  });

  it('is offered for a disabled user awaiting approval, beside Enable…', async () => {
    const { el } = await pane({ ...NINA, enabled: false } as UserObj, true);
    expect(el.querySelector('.kit-page-heading')!.textContent).toContain('Disabled');
    expect(button(el, 'Enable…')).toBeTruthy();
    expect(button(el, 'Approve…')).toBeTruthy();
  });

  it('is not offered without write', async () => {
    const { el } = await pane({ ...NINA, permissions: ['read'] } as unknown as UserObj, true);
    expect(button(el, 'Approve…')).toBeUndefined();
  });
});

describe('Unverified email in the head', () => {
  it('marks an unverified user beside the name, a verified one not, and offers nothing to verify', async () => {
    const { el } = await pane({ ...APPROVED, email_verified: false } as UserObj);
    const pill = [...el.querySelectorAll<HTMLElement>('.kit-page-heading .kit-pill')].find((p) => p.textContent!.trim() === 'Unverified');
    expect(pill?.classList.contains('warn')).toBe(true);
    expect(pill?.title).toBe('The address has not been confirmed since it was last set');
    expect(el.textContent).not.toMatch(/mark.*verified/i);
    TestBed.resetTestingModule();
    const verified = await pane({ ...APPROVED, email_verified: true } as UserObj);
    expect(verified.el.querySelector('.kit-page-heading')!.textContent).not.toContain('Unverified');
  });
});
