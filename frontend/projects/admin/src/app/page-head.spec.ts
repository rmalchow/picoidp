import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { PageHead } from '@shared-ui';
import { NoticeRow } from './page-head';
import { Notices } from './notices';

@Component({
  imports: [PageHead, NoticeRow],
  template: `
    <kit-page-head>
      <nav class="kit-crumbs">@if (loaded()) { Directory }</nav>
      <div class="kit-page-heading"><h1>Users</h1></div>
      <button type="button" class="kit-ph-actions">New</button>
      <p class="kit-page-sub"></p>
      <nav class="kit-tabs">@if (loaded()) { <a>Attributes</a> }</nav>
      <idp-notice-row class="kit-ph-notice" />
    </kit-page-head>
  `,
})
class Host {
  readonly loaded = signal(false);
}

describe('PageHead', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([])] }));

  it('keeps its four rows, empty or not, and puts each part in its row, the actions in the headline; the notice row follows them', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const rows = () => [...el.querySelectorAll('kit-page-head > div')].map((d) => [d.className, d.textContent!.replace(/\s+/g, ' ').trim()]);
    expect(rows()).toEqual([['kit-ph-crumbs', ''], ['kit-ph-title', 'UsersNew'], ['kit-ph-sub', ''], ['kit-ph-tabs', '']]);
    // The notice row is the caller's element, not a wrapper: it is empty here, and the shared CSS hides it while empty (page.css).
    expect(el.querySelector('kit-page-head > .kit-ph-notice')!.textContent!.trim()).toBe('');
    fixture.componentInstance.loaded.set(true);
    fixture.detectChanges();
    expect(rows()).toEqual([['kit-ph-crumbs', 'Directory'], ['kit-ph-title', 'UsersNew'], ['kit-ph-sub', ''], ['kit-ph-tabs', 'Attributes']]);
  });

  it('shows the notice in the notice row, in the page flow, until it is dismissed', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    TestBed.inject(Notices).say('Saved.');
    fixture.detectChanges();
    const notice = el.querySelector('.kit-ph-notice kit-notice') as HTMLElement;
    expect(notice).not.toBeNull();
    expect(notice.classList.contains('ok')).toBe(true);
    expect(notice.getAttribute('role')).toBe('status');
    expect(notice.textContent).toContain('Saved.');
    notice.querySelector<HTMLButtonElement>('.kit-notice-actions button')!.click();
    fixture.detectChanges();
    expect(el.querySelector('kit-notice')).toBeNull();
    expect(TestBed.inject(Notices).message()).toBeNull();
  });
});
