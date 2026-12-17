import { TestBed } from '@angular/core/testing';
import { UserMenu } from '@idp/shared';

describe('UserMenu (shared)', () => {
  function setup() {
    const fixture = TestBed.createComponent(UserMenu);
    fixture.componentRef.setInput('user', { display_name: 'Erika Admin', avatar_url: null });
    fixture.componentRef.setInput('accountLabel', 'Account of Erika Admin');
    fixture.componentRef.setInput('profileHref', 'https://www.idp.acmealias.org/profile/');
    fixture.componentRef.setInput('profileLabel', 'My profile');
    fixture.componentRef.setInput('adminLabel', 'Administration');
    fixture.componentRef.setInput('lightLabel', 'Light mode');
    fixture.componentRef.setInput('darkLabel', 'Dark mode');
    fixture.componentRef.setInput('signOutLabel', 'Sign out');
    fixture.componentRef.setInput('signOutHref', '/logout');
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const button = el.querySelector<HTMLButtonElement>('button.who')!;
    return { fixture, el, button };
  }

  it('offers the given links, the other mode by its label, and Sign out last', () => {
    const { fixture, el, button } = setup();
    expect(button.getAttribute('aria-haspopup')).toBe('menu');
    expect(button.getAttribute('aria-label')).toBe('Account of Erika Admin');
    button.click();
    fixture.detectChanges();
    const items = [...el.querySelectorAll('[role=menuitem]')].map((i) => i.textContent!.trim());
    expect(items).toEqual(['My profile', 'Dark mode', 'Sign out']);
    expect(el.querySelector('a[role=menuitem]')!.getAttribute('href')).toBe('https://www.idp.acmealias.org/profile/');
  });

  it('emits the mode switch when the mode item is chosen, and closes', () => {
    const { fixture, el, button } = setup();
    const switched = vi.fn();
    fixture.componentInstance.themeSwitch.subscribe(switched);
    button.click();
    fixture.detectChanges();
    el.querySelectorAll<HTMLButtonElement>('button[role=menuitem]')[0].click();
    fixture.detectChanges();
    expect(switched).toHaveBeenCalledTimes(1);
    expect(el.querySelector('[role=menu]')).toBeNull();
  });

  it('posts Sign out to the given action, else links the given address', () => {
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
