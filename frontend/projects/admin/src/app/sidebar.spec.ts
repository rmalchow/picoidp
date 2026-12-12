import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, UrlTree, provideRouter } from '@angular/router';
import { AdminApi, type Approvals, type DirObject, type Permission } from './admin-api';
import { rootGuard } from './app.routes';
import { holdsWholeDirectory, writesRootFolder } from './rules';
import { Sidebar, sectionOf } from './sidebar';

function render(audit: boolean, settings: boolean, pending: Approvals | null = null): HTMLElement {
  TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { viewing: signal(null), session: signal(null), pending: signal(pending) } }] });
  const fixture = TestBed.createComponent(Sidebar);
  fixture.componentRef.setInput('audit', audit);
  fixture.componentRef.setInput('settings', settings);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}

const after = (el: HTMLElement) => {
  const items = [...el.querySelectorAll('nav > *')].map((n) => n.textContent!.trim());
  const i = items.indexOf('Administration');
  return i < 0 ? null : items.slice(i + 1);
};

describe('Sidebar', () => {
  it('lists Audit log, then Settings, under Administration', () => {
    expect(after(render(true, true))).toEqual(['Audit log', 'Settings']);
  });

  it('lists Settings alone for write on the root folder without admin', () => {
    expect(after(render(false, true))).toEqual(['Settings']);
  });

  it('shows no Administration heading when neither is offered', () => {
    expect(after(render(false, false))).toBeNull();
  });

  it('highlights Settings on its page', () => {
    expect(sectionOf('/settings', null)).toBe('settings');
  });

  const top = (el: HTMLElement) => [...el.querySelectorAll('nav > *')].slice(0, 3).map((n) => n.textContent!.replace(/\s+/g, ' ').trim());

  it('lists Pending approvals directly below Overview for an approver, without a number while nothing waits', () => {
    expect(top(render(false, false, { approver: true, signups: 0, requests: 0 }))).toEqual(['Overview', 'Pending approvals', 'Directory']);
    expect(sectionOf('/approvals', null)).toBe('approvals');
  });

  it('counts the sign-ups and group requests waiting', () => {
    const el = render(false, false, { approver: true, signups: 1, requests: 2 });
    expect(el.querySelector('a[href="/approvals"] .count')!.textContent!.trim()).toBe('3');
  });

  it('does not list Pending approvals for a caller who decides nothing', () => {
    expect(top(render(false, false, { approver: false, signups: 0, requests: 0 }))).toEqual(['Overview', 'Directory', 'Users']);
    TestBed.resetTestingModule();
    expect(render(false, false).querySelector('a[href="/approvals"]')).toBeNull();
  });
});

describe('rootGuard', () => {
  const root = (permissions: Permission[]) =>
    ({ id: 'root', kind: 'folder', name: '/', folder_id: null, permissions, created_at: '', updated_at: '' }) as DirObject;

  async function run(rule: typeof writesRootFolder, permissions: Permission[]) {
    const session = signal({ user: {} as never, roots: [root(permissions)], profile_url: '', version: 'dev' });
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: AdminApi, useValue: { session } }] });
    const out = await TestBed.runInInjectionContext(() => rootGuard(rule)({} as never, {} as never) as Promise<boolean | UrlTree>);
    return out instanceof UrlTree ? TestBed.inject(Router).serializeUrl(out) : out;
  }

  it('admits a writer of the root folder to Settings, and sends a reader to the Overview', async () => {
    expect(await run(writesRootFolder, ['read', 'write'])).toBe(true);
    TestBed.resetTestingModule();
    expect(await run(writesRootFolder, ['read'])).toBe('/');
  });

  it('keeps the audit log for admin on the root folder', async () => {
    expect(await run(holdsWholeDirectory, ['read', 'write'])).toBe('/');
  });
});
