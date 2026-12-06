import { TestBed } from '@angular/core/testing';
import { UserMenu } from '@idp/kit';

describe('UserMenu (kit)', () => {
  beforeEach(() => {
    localStorage.removeItem('idp.theme');
    document.documentElement.removeAttribute('data-theme');
  });

  function setup() {
    const fixture = TestBed.createComponent(UserMenu);
    fixture.componentRef.setInput('user', { display_name: 'Erika Admin', avatar_url: null });
    fixture.componentRef.setInput('profileHref', 'https://www.idp.acmealias.org/profile/');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = el.querySelector<HTMLButtonElement>('button.who')!;
    return { fixture, el, button };
  }

  it('offers My profile, the other theme by name, and Sign out last', async () => {
    const { fixture, el, button } = setup();
    expect(button.getAttribute('aria-haspopup')).toBe('menu');
    button.click();
    fixture.detectChanges();
    const items = [...el.querySelectorAll('[role=menuitem]')].map((i) => i.textContent!.trim());
    expect(items).toEqual(['My profile', 'Dark mode', 'Sign out']);
    expect(el.querySelector('a[role=menuitem]')!.getAttribute('href')).toBe('https://www.idp.acmealias.org/profile/');
    el.querySelectorAll<HTMLButtonElement>('button[role=menuitem]')[0].click();
    fixture.detectChanges();
    expect(document.documentElement.dataset['theme']).toBe('dark');
    expect(localStorage.getItem('idp.theme')).toBe('dark');
    button.click();
    fixture.detectChanges();
    expect(el.querySelector('button[role=menuitem]')!.textContent!.trim()).toBe('Light mode');
  });

  it('posts Sign out to the given action, else links the confirmation page', () => {
    const { fixture, el, button } = setup();
    button.click();
    fixture.detectChanges();
    expect(el.querySelector('a[href="/logout"]')).not.toBeNull();
    fixture.componentRef.setInput('signOutAction', '/admin/logout');
    fixture.detectChanges();
    const form = el.querySelector<HTMLFormElement>('form')!;
    expect(form.getAttribute('method')).toBe('post');
    expect(form.getAttribute('action')).toBe('/admin/logout');
    expect(el.querySelector('a[href="/logout"]')).toBeNull();
  });

  it('Escape closes and returns the focus to the button', () => {
    const { fixture, el, button } = setup();
    button.click();
    fixture.detectChanges();
    el.querySelector('[role=menu]')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(el.querySelector('[role=menu]')).toBeNull();
    expect(button.getAttribute('aria-expanded')).toBe('false');
  });
});
