import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { PageHead } from './page-head';
import { Notices } from './notices';

@Component({
  imports: [PageHead],
  template: `
    <idp-page-head>
      @if (loaded()) { <nav class="adm-crumbs">Directory</nav> }
      <div class="page-title"><h1>Users</h1></div>
      @if (loaded()) { <nav class="kit-tabs"><a>Attributes</a></nav> }
    </idp-page-head>
  `,
})
class Host {
  readonly loaded = signal(false);
}

describe('PageHead', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([])] }));

  it('keeps its four rows, empty or not, and puts each part in its row', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const rows = () => [...el.querySelectorAll('idp-page-head > div')].map((d) => [d.className, d.textContent!.trim()]);
    expect(rows()).toEqual([['ph-crumbs', ''], ['ph-title', 'Users'], ['ph-sub', ''], ['ph-tabs', ''], ['page-notice', '']]);
    fixture.componentInstance.loaded.set(true);
    fixture.detectChanges();
    expect(rows()).toEqual([['ph-crumbs', 'Directory'], ['ph-title', 'Users'], ['ph-sub', ''], ['ph-tabs', 'Attributes'], ['page-notice', '']]);
  });

  it('shows the notice in the notice row, in the page flow, until it is dismissed', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    TestBed.inject(Notices).say('Saved.');
    fixture.detectChanges();
    const notice = el.querySelector('.page-notice idp-notice') as HTMLElement;
    expect(notice).not.toBeNull();
    expect(notice.classList.contains('ok')).toBe(true);
    expect(notice.getAttribute('role')).toBe('status');
    expect(notice.textContent).toContain('Saved.');
    notice.querySelector<HTMLButtonElement>('.notice-dismiss')!.click();
    fixture.detectChanges();
    expect(el.querySelector('idp-notice')).toBeNull();
    expect(TestBed.inject(Notices).message()).toBeNull();
  });
});
