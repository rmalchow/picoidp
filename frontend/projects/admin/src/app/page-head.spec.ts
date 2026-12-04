import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { PageHead } from './page-head';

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
  it('keeps its four rows, empty or not, and puts each part in its row', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const rows = () => [...el.querySelectorAll('idp-page-head > div')].map((d) => [d.className, d.textContent!.trim()]);
    expect(rows()).toEqual([['ph-crumbs', ''], ['ph-title', 'Users'], ['ph-sub', ''], ['ph-tabs', '']]);
    fixture.componentInstance.loaded.set(true);
    fixture.detectChanges();
    expect(rows()).toEqual([['ph-crumbs', 'Directory'], ['ph-title', 'Users'], ['ph-sub', ''], ['ph-tabs', 'Attributes']]);
  });
});
