import {
  ChangeDetectionStrategy, Component, ElementRef, afterNextRender, inject,
} from '@angular/core';
import { Confirm, Icon, Pager, Paging } from '@idp/shared';
import { Combobox, Notice, PageHead, TopBar, Toggle, UserMenu, AppTiles, AppLogo, type Application, type ThemeBrand } from '@shared-ui';

/** Fixed sample data: nothing here is fetched. */
const PEOPLE = ['Alice Lin', 'Alan Park', 'Bea Stone', 'Carl Diaz'];
const TOKENS = ['--color-bg', '--color-surface', '--color-border', '--color-primary', '--color-danger', '--color-link'];
const APPS: Application[] = [
  { client_id: 'wiki', name: 'Wiki', launch_url: '#' },
  { client_id: 'crm', name: 'CRM', launch_url: '#' },
];
const BRAND: ThemeBrand = { wordmark: 'Example', logo_url: null, topbar: 'follow' };

/**
 * The reference page (development only, `ng serve reference`): the shared components and the app's own styles,
 * rendered with fixed data, so that the page cannot drift from the components. Not part of the apps' bundles.
 * The screenshot check (development/reference-shots/shots.py) renders it in both themes at three widths.
 */
@Component({
  selector: 'idp-reference',
  imports: [Combobox, Confirm, Icon, Notice, Pager, PageHead, TopBar, Toggle, UserMenu, AppTiles, AppLogo],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <main class="ref">
      <kit-page-head>
        <nav class="kit-crumbs" aria-label="Location"><ol><li><a href="#tokens">Reference</a></li><li aria-current="page">Shared UI</li></ol></nav>
        <div class="kit-page-heading"><span class="kit-big-ico plain" aria-hidden="true"><kit-icon name="layout" /></span><h1>Shared UI reference</h1></div>
        <p class="kit-page-sub">Real components with fixed sample data. Development only.</p>
      </kit-page-head>

      <section aria-labelledby="s-tokens">
        <h2 id="s-tokens">Colour and type tokens</h2>
        <table>
          <tr><th>Token</th><th>Swatch</th></tr>
          @for (t of tokens; track t) {
            <tr><td><code>{{ t }}</code></td><td><span class="swatch" [style.background]="'var(' + t + ')'"></span></td></tr>
          }
        </table>
        <h3>Heading level three</h3>
        <p>Body text, <a href="#tokens">a link</a>, <code>inline code</code> and <span class="muted">muted text</span>.</p>
      </section>

      <section aria-labelledby="s-pager">
        <h2 id="s-pager">Pager</h2>
        <kit-pager [paging]="firstPage" />
        <kit-pager [paging]="middlePage" />
      </section>

      <section aria-labelledby="s-combobox">
        <h2 id="s-combobox">Combobox</h2>
        <div class="ref-narrow">
          <kit-combobox label="Choose person" placeholder="Choose" query="Alice Lin" clearLabel="Clear" [lookUp]="lookUp" />
          <kit-combobox label="Search people" placeholder="Search" noMatch="Nothing found." [lookUp]="lookUp" />
        </div>
      </section>

      <section aria-labelledby="s-toggles">
        <h2 id="s-toggles">Toggles and segmented control</h2>
        <kit-toggle label="Off switch">Off</kit-toggle>
        <kit-toggle [checked]="true" label="On switch">On</kit-toggle>
        <kit-toggle [disabled]="true" label="Disabled switch">Disabled</kit-toggle>
        <div class="kit-seg" role="group" aria-label="Segments">
          <button class="is-active" aria-pressed="true">One</button>
          <button aria-pressed="false">Two</button>
          <button aria-pressed="false">Three</button>
        </div>
      </section>

      <section aria-labelledby="s-menus">
        <h2 id="s-menus">Menus, dialogs and confirm</h2>
        <div class="kit-menu" role="menu">
          <button role="menuitem">First action</button>
          <button role="menuitem">Second action</button>
          <hr>
          <button role="menuitem" class="danger">Danger action</button>
        </div>
        <kit-confirm label="Remove" question="Remove this item?" icon="delete" confirmLabel="Remove" cancelLabel="Cancel" />
      </section>

      <section aria-labelledby="s-rows">
        <h2 id="s-rows">Pills, chips, rows and lists</h2>
        <div>
          <span class="kit-pill ok">OK</span>
          <span class="kit-pill warn">Warning</span>
          <span class="kit-pill bad">Bad</span>
          <span class="kit-pill info">Info</span>
          <span class="kit-pill">Neutral</span>
        </div>
        <div class="kit-card"><div class="kit-card-body">
          <div class="kit-rows">
            <div class="kit-row">
              <div class="kit-chip"><div class="kit-chip-body"><div class="kit-chip-l1"><span class="kit-chip-name">Row one</span></div></div></div>
              <div class="kit-row-meta">Fixed meta text</div>
            </div>
            <div class="kit-row">
              <div class="kit-chip is-inactive"><div class="kit-chip-body"><div class="kit-chip-l1"><span class="kit-chip-name">Inactive row</span></div></div></div>
            </div>
          </div>
          <div class="kit-list-foot">Two rows shown</div>
        </div></div>
      </section>

      <section aria-labelledby="s-cards">
        <h2 id="s-cards">Cards, tabs, buttons and fields</h2>
        <div class="ref-grid">
          <section class="kit-card">
            <div class="kit-card-head">Card head</div><div class="kit-card-body-padded">
            <div class="kit-card-pad">Card body with padding.</div>
          </div></section>
        </div>
        <nav class="kit-tabs" aria-label="Tabs"><a href="#s-cards" aria-current="page">Active tab</a><a href="#s-cards">Second tab</a></nav>
        <div class="kit-stack">
          <div>
            <button class="kit-btn">Default</button>
            <button class="kit-btn primary">Primary</button>
            <button class="kit-btn ghost">Ghost</button>
            <button class="kit-btn danger">Danger</button>
            <button class="kit-btn icon" aria-label="Close"><kit-icon name="x" /></button>
          </div>
        </div>
        <form class="kit-form" (submit)="$event.preventDefault()">
          <label>Name <input type="text" value="Fixed name"></label>
          <label>Invalid <input type="text" value="Wrong" aria-invalid="true"></label>
          <div class="kit-field-error">The name is not valid.</div>
          <label>Disabled <input type="text" value="Disabled" disabled></label>
        </form>
      </section>

      <section aria-labelledby="s-notices">
        <h2 id="s-notices">Notices</h2>
        <kit-notice tone="info"><p>A neutral notice.</p></kit-notice>
        <kit-notice tone="ok" [dismissible]="true" dismissLabel="Dismiss"><p>A notice the reader can dismiss.</p></kit-notice>
        <kit-notice tone="bad"><p>A notice for a failed action.</p></kit-notice>
      </section>

      <section aria-labelledby="s-shell">
        <h2 id="s-shell">Shell and applications</h2>
        <kit-top-bar href="#" name="Example" sub="Section" [brand]="brand">
          <button leading type="button" class="kit-btn icon" aria-label="Sections"><kit-icon name="menu" /></button>
          <input type="search" value="Search" aria-label="Search" />
          <kit-user-menu end [user]="user" accountLabel="Account of Alex Example" profileLabel="My profile" adminLabel="Administration"
            lightLabel="Light" darkLabel="Dark" signOutLabel="Sign out" [dark]="false" />
        </kit-top-bar>
        <kit-app-tiles heading="Applications" [apps]="apps" />
        <kit-app-logo />
      </section>
    </main>
  `,
  styles: `
    .ref { display: grid; gap: var(--space-5); max-width: 72rem; margin: 0 auto; padding: var(--space-5) var(--space-4); }
    section { display: grid; gap: var(--space-3); align-items: start; }
    .swatch { display: inline-block; width: 4rem; height: 1rem; border: var(--border-width) solid var(--color-border); }
    .ref-narrow { display: grid; gap: var(--space-3); max-width: 24rem; }
    .kit-menu { position: static; max-width: 16rem; }
    .ref-grid { display: grid; gap: var(--space-4); grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); }
  `,
})
export class ReferencePage {
  protected readonly tokens = TOKENS;
  protected readonly brand = BRAND;
  protected readonly apps = APPS;
  protected readonly user = { display_name: 'Alex Example', avatar_url: null };
  protected readonly lookUp = (q: string): Promise<string[]> =>
    Promise.resolve(PEOPLE.filter((n) => n.toLowerCase().includes(q.trim().toLowerCase())));
  protected readonly firstPage = new Paging<unknown>(10);
  protected readonly middlePage = new Paging<unknown>(25);

  constructor() {
    // The account menu is drawn open, as the apps' menu is when clicked; the page's last section, so the list
    // it opens over nothing else.
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    this.middlePage.page.set(3);
    this.middlePage.next.set('cursor');
    afterNextRender(() => host.querySelector<HTMLButtonElement>('kit-user-menu .who')?.click());
  }
}
