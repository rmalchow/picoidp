import { TestBed } from '@angular/core/testing';
import { ReferencePage } from './reference-page';

describe('ReferencePage', () => {
  function render(): HTMLElement {
    TestBed.configureTestingModule({});
    const f = TestBed.createComponent(ReferencePage);
    f.detectChanges();
    return f.nativeElement as HTMLElement;
  }

  it('draws its sections with the real components, each under a heading', () => {
    const el = render();
    const headings = Array.from(el.querySelectorAll('section > h2')).map((h) => h.textContent!.trim());
    expect(headings).toEqual([
      'Colour and type tokens',
      'Pager',
      'Combobox',
      'Toggles and segmented control',
      'Menus, dialogs and confirm',
      'Pills, chips, rows and lists',
      'Cards, tabs, buttons and fields',
      'Notices',
      'Shell and applications',
    ]);
    expect(el.querySelector('kit-page-head h1')!.textContent).toBe('Shared UI reference');
    expect(el.querySelectorAll('idp-pager').length).toBe(2);
    expect(el.querySelectorAll('kit-combobox').length).toBe(2);
    expect(el.querySelectorAll('kit-toggle').length).toBe(3);
    expect(el.querySelectorAll('kit-notice').length).toBe(3);
    expect(el.querySelector('kit-top-bar kit-user-menu')).not.toBeNull();
  });

  it('uses fixed sample data only: the account menu shows the sample name', () => {
    const el = render();
    expect(el.querySelector('kit-user-menu')!.textContent).toContain('Alex Example');
  });
});
