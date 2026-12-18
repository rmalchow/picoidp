import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { AppLogo, Icon } from '@idp/shared';
import { AdminApi, type ClientObj } from './admin-api';
import { loadCatalogue, pngOf, type CatalogueLogo } from './logo-catalogue';
import { T, t } from './i18n';
import { Action, Notices } from './notices';
import { can } from './rules';

const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

/**
 * A client's App icon card (client-logos design Decision 8): the current icon and where it shows; for a
 * caller holding `write`, a searchable grid of "None" and the logo catalogue and an upload, each
 * choice applied at once and answered with the client. A catalogue logo is uploaded as a PNG
 * (logo-catalogue-frontend design Decision 1).
 */
@Component({
  selector: 'idp-client-logo',
  imports: [AppLogo, Icon, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="kit-card">
      <div class="kit-card-head">
        <h2>{{ 'admin.logo.title' | t }}</h2>
        @if (can(obj(), 'write')) {
          <button type="button" class="kit-btn ghost" [attr.aria-expanded]="open()" (click)="toggle()">
            @if (open()) { <kit-icon name="x" /> {{ 'admin.common.close' | t }} } @else { <kit-icon name="edit" /> {{ 'admin.logo.change' | t }} }
          </button>
        }
      </div>
      <div class="kit-card-body-padded current">
        <div class="icon">
          <kit-app-logo [src]="obj().logo_url" />
          @if (!obj().logo) { <span>{{ 'admin.logo.no_logo' | t }}</span> }
        </div>
        @if (open()) {
          <!-- The edit state (client-logo-labels): beside the icon an upload box that also takes a dropped
               image, the catalogue below; a pick, upload or drop applies at once and closes it. -->
          <div class="drop" [class.over]="over()" [class.is-inactive]="busy()"
            (dragover)="$event.preventDefault(); over.set(true)" (dragleave)="over.set(false)" (drop)="drop($event)">
            <span>{{ 'admin.logo.drop' | t }}</span>
            <label class="kit-btn">
              <kit-icon name="upload" /> {{ (busy() ? 'admin.logo.working' : 'admin.logo.upload') | t }}
              <input type="file" class="visually-hidden" accept="image/png,image/jpeg,image/webp" [attr.aria-label]="'admin.logo.upload_label' | t"
                [disabled]="busy()" (change)="upload($event)" />
            </label>
            <span class="muted small">{{ 'admin.logo.formats' | t }}</span>
          </div>
        }
        <span class="muted small where">{{ 'admin.logo.where' | t }}</span>
      </div>
      @if (error(); as e) { <p class="kit-notice bad kit-card-pad" role="alert">{{ e }}</p> }
      @if (open()) {
        <div class="kit-card-body-padded picker">
          <div class="bar">
            <input type="search" [placeholder]="'admin.logo.search' | t" [attr.aria-label]="'admin.logo.search_label' | t" [value]="query()" (input)="query.set($any($event.target).value)" />
          </div>
          <div class="grid" role="group" [attr.aria-label]="'admin.logo.logos' | t">
            <button type="button" class="cell" [attr.aria-pressed]="obj().logo === ''" [disabled]="busy()" (click)="pick()">
              <kit-app-logo [src]="null" /><span>{{ 'admin.logo.none' | t }}</span>
            </button>
            @if (catalogue()) {
              @for (l of shown(); track l.name) {
                <button type="button" class="cell" [disabled]="busy()" (click)="pick(l)">
                  <kit-app-logo [src]="l.src" /><span>{{ l.title }}</span>
                </button>
              } @empty {
                <p class="muted">{{ 'admin.logo.no_match' | t }}</p>
              }
            } @else {
              <p class="muted">{{ 'admin.logo.loading' | t }}</p>
            }
          </div>
          <p class="muted small"><a href="app-logo-credits.html" target="_blank" rel="noopener">{{ 'admin.logo.credits' | t }}</a></p>
        </div>
      }
    </section>
  `,
  styles: `
    .kit-card-body-padded.current { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding-top: var(--section-padding); }
    .icon { display: flex; align-items: center; gap: var(--space-3); }
    .where { flex-basis: 100%; margin: 0; }
    .kit-card-body-padded.picker { border-top: 1px solid var(--color-border); }
    .drop {
      flex: 1; min-width: 16rem; display: flex; flex-direction: column; align-items: center; gap: var(--space-2); text-align: center;
      padding: var(--space-3);
      border: 2px dashed var(--color-border); border-radius: var(--radius-m);
    }
    .drop.over { border-color: var(--color-primary); background: var(--color-primary-subtle); }
    .drop.is-inactive { opacity: 0.6; pointer-events: none; }
    .drop .small { margin: 0; }
    .bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); margin-bottom: var(--space-4); }
    .bar input[type='search'] { flex: 1; min-width: 12rem; max-width: 24rem; }
    .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(6.5rem, 1fr)); gap: var(--space-2); }
    .cell {
      display: flex; flex-direction: column; align-items: center; gap: var(--space-1); height: auto;
      padding: var(--space-2); font-size: var(--font-size-s); font-weight: 400; text-align: center;
      background: var(--color-surface); border: 1px solid transparent; border-radius: var(--radius-m);
    }
    .grid > p { grid-column: 1 / -1; margin: 0; }
    .cell span { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .cell:hover { background: var(--color-surface-hover); }
    .cell[aria-pressed='true'] { border-color: var(--color-primary); background: var(--color-primary-subtle); }
    .small { font-size: var(--font-size-s); margin: var(--space-3) 0 0; }
  `,
})
export class ClientLogo {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<ClientObj>();
  readonly changed = output<ClientObj>();
  protected readonly can = can;
  protected readonly open = signal(false);
  private readonly action = new Action();
  protected readonly busy = this.action.busy;
  protected readonly query = signal('');
  /** An image is being dragged over the upload box. */
  protected readonly over = signal(false);
  protected readonly error = this.action.error;
  protected readonly catalogue = signal<readonly CatalogueLogo[] | null>(null);

  /** The catalogue's logos whose title or name contains the search, case ignored. */
  protected readonly shown = computed(() => {
    const all = this.catalogue() ?? [];
    const q = this.query().trim().toLowerCase();
    return q ? all.filter((l) => l.title.toLowerCase().includes(q) || l.name.includes(q)) : all;
  });


  /** Opens or closes the choice; opening loads the catalogue the first time. */
  protected toggle(): void {
    this.open.set(!this.open());
    if (this.open() && !this.catalogue()) {
      void this.action.run(async () => this.catalogue.set(await loadCatalogue()));
    }
  }

  /** "None": removes the logo. */
  protected pick(l?: CatalogueLogo): Promise<void> {
    const c = this.obj();
    if (!l) return this.apply(() => this.api.setClientLogo(c.id, ''), t('admin.logo.removed', { client: c.name }));
    return this.apply(async () => this.api.uploadClientLogo(c.id, await pngOf(l.svg)), t('admin.logo.picked', { client: c.name, title: l.title }));
  }

  protected upload(e: Event): void {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (file) this.send(file);
  }

  /** An image dropped on the upload box, uploaded like a chosen one. */
  protected drop(e: DragEvent): void {
    e.preventDefault();
    this.over.set(false);
    const file = e.dataTransfer?.files[0];
    if (file && !this.busy()) this.send(file);
  }

  private send(file: File): void {
    if (!IMAGE_TYPES.includes(file.type)) {
      this.error.set(t('admin.logo.choose_type'));
      return;
    }
    const c = this.obj();
    void this.apply(() => this.api.uploadClientLogo(c.id, file), t('admin.logo.uploaded_for', { client: c.name }));
  }

  /** One logo write; the client it answers with replaces the editor's, and the choice closes. */
  private async apply(op: () => Promise<ClientObj>, done: string): Promise<void> {
    await this.action.run(async () => {
      this.changed.emit(await op());
      this.notices.say(done);
      this.open.set(false);
      this.query.set('');
    });
  }
}
