import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { AppLogo, Icon } from '@idp/kit';
import { AdminApi, type ClientObj } from './admin-api';
import { APP_LOGOS } from './app-logos';
import { T, t } from './i18n';
import { Action, Notices } from './notices';
import { can } from './rules';

const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

/**
 * A client's Logo card (client-logos design Decision 8): the current logo and what it is; for a
 * caller holding `write`, a searchable grid of "None" and the built-in logos and an upload, each
 * choice applied at once and answered with the client.
 */
@Component({
  selector: 'idp-client-logo',
  imports: [AppLogo, Icon, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>{{ 'logo.title' | t }}</h2>
        @if (can(obj(), 'write')) {
          <button type="button" class="ghost" [attr.aria-expanded]="open()" (click)="open.set(!open())">
            @if (open()) { <idp-icon name="x" /> {{ 'common.close' | t }} } @else { <idp-icon name="edit" /> {{ 'logo.change' | t }} }
          </button>
        }
      </div>
      <div class="card-pad current">
        <idp-app-logo [src]="obj().logo_url" />
        <span>{{ what() }}</span>
      </div>
      @if (error(); as e) { <p class="kit-msg bad card-pad" role="alert">{{ e }}</p> }
      @if (open()) {
        <div class="card-pad picker">
          <div class="bar">
            <input type="search" [placeholder]="'logo.search' | t" [attr.aria-label]="'logo.search_label' | t" [value]="query()" (input)="query.set($any($event.target).value)" />
            <label class="upload" [class.off]="busy()">
              <idp-icon name="upload" /> {{ (busy() ? 'logo.working' : 'logo.upload') | t }}
              <input type="file" class="visually-hidden" accept="image/png,image/jpeg,image/webp" [attr.aria-label]="'logo.upload_label' | t"
                [disabled]="busy()" (change)="upload($event)" />
            </label>
          </div>
          <div class="grid" role="group" [attr.aria-label]="'logo.logos' | t">
            <button type="button" class="cell" [attr.aria-pressed]="obj().logo === ''" [disabled]="busy()" (click)="pick('', '')">
              <idp-app-logo [src]="null" /><span>{{ 'logo.none' | t }}</span>
            </button>
            @for (l of shown(); track l.name) {
              <button type="button" class="cell" [attr.aria-pressed]="obj().logo === l.name" [disabled]="busy()" (click)="pick(l.name, l.title)">
                <idp-app-logo [src]="'/static/app-logos/' + l.name + '.svg'" /><span>{{ l.title }}</span>
              </button>
            } @empty {
              <p class="muted">{{ 'logo.no_match' | t }}</p>
            }
          </div>
          <p class="muted small">{{ 'logo.formats' | t }}</p>
        </div>
      }
    </section>
  `,
  styles: `
    .card-pad.current { display: flex; align-items: center; gap: var(--space-3); padding-bottom: var(--space-4); }
    .card-pad.picker { border-top: 1px solid var(--color-border); padding-bottom: var(--space-4); }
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
  protected readonly error = this.action.error;

  /** The built-in logos whose title or name contains the search, case ignored. */
  protected readonly shown = computed(() => {
    const q = this.query().trim().toLowerCase();
    return q ? APP_LOGOS.filter((l) => l.title.toLowerCase().includes(q) || l.name.includes(q)) : APP_LOGOS;
  });

  /** What the current logo is: "‹title› · built-in", "Uploaded image" or "No logo". */
  protected readonly what = computed(() => {
    const logo = this.obj().logo ?? '';
    if (logo === '') return t('logo.no_logo');
    if (logo === 'upload') return t('logo.uploaded');
    return t('logo.builtin', { title: APP_LOGOS.find((l) => l.name === logo)?.title ?? logo });
  });

  protected pick(name: string, title: string): Promise<void> {
    const c = this.obj();
    const done = name ? t('logo.now_builtin', { client: c.name, title }) : t('logo.removed', { client: c.name });
    return this.apply(() => this.api.setClientLogo(c.id, name), done);
  }

  protected upload(e: Event): void {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (!IMAGE_TYPES.includes(file.type)) {
      this.error.set(t('logo.choose_type'));
      return;
    }
    const c = this.obj();
    void this.apply(() => this.api.uploadClientLogo(c.id, file), t('logo.uploaded_for', { client: c.name }));
  }

  /** One logo write; the client it answers with replaces the editor's. The panel stays open. */
  private async apply(op: () => Promise<ClientObj>, done: string): Promise<void> {
    await this.action.run(async () => {
      this.changed.emit(await op());
      this.notices.say(done);
    });
  }
}
