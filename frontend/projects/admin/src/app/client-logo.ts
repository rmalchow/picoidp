import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { AppLogo, Icon, apiError } from '@idp/kit';
import { AdminApi, type ClientObj } from './admin-api';
import { APP_LOGOS } from './app-logos';
import { Notices } from './notices';
import { can } from './rules';

const IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/webp'];

/**
 * A client's Logo card (client-logos design Decision 8): the current logo and what it is; for a
 * caller holding `write`, a searchable grid of "None" and the built-in logos and an upload, each
 * choice applied at once and answered with the client.
 */
@Component({
  selector: 'idp-client-logo',
  imports: [AppLogo, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card flush">
      <div class="kit-section-head">
        <h2>Logo</h2>
        @if (can(obj(), 'write')) {
          <button type="button" class="ghost" [attr.aria-expanded]="open()" (click)="open.set(!open())">
            @if (open()) { <idp-icon name="x" /> Close } @else { <idp-icon name="edit" /> Change… }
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
            <input type="search" placeholder="Search logos…" aria-label="Search logos" [value]="query()" (input)="query.set($any($event.target).value)" />
            <label class="upload" [class.off]="busy()">
              <idp-icon name="upload" /> {{ busy() ? 'Working…' : 'Upload image…' }}
              <input type="file" class="visually-hidden" accept="image/png,image/jpeg,image/webp" aria-label="Upload a logo image"
                [disabled]="busy()" (change)="upload($event)" />
            </label>
          </div>
          <div class="grid" role="group" aria-label="Logos">
            <button type="button" class="cell" [attr.aria-pressed]="obj().logo === ''" [disabled]="busy()" (click)="pick('', 'None')">
              <idp-app-logo [src]="null" /><span>None</span>
            </button>
            @for (l of shown(); track l.name) {
              <button type="button" class="cell" [attr.aria-pressed]="obj().logo === l.name" [disabled]="busy()" (click)="pick(l.name, l.title)">
                <idp-app-logo [src]="'/static/app-logos/' + l.name + '.svg'" /><span>{{ l.title }}</span>
              </button>
            } @empty {
              <p class="muted">No built-in logo matches. Upload the application's own image instead.</p>
            }
          </div>
          <p class="muted small">PNG, JPEG or WebP, at most 2 MiB; scaled down to 256 × 256.</p>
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
    label.upload {
      display: inline-flex; align-items: center; gap: var(--space-2); margin: 0; min-height: var(--control-height); padding: 0 var(--space-3);
      font-size: var(--font-size-m); font-weight: 500; color: var(--color-text); cursor: pointer; white-space: nowrap;
      background: var(--color-surface); border: 1px solid var(--color-border-strong); border-radius: var(--radius-m);
    }
    label.upload:hover { background: var(--color-surface-hover); }
    label.upload:has(input:focus-visible) { box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    label.upload.off { color: var(--color-disabled-text); border-color: var(--color-disabled-border); cursor: not-allowed; }
  `,
})
export class ClientLogo {
  private readonly api = inject(AdminApi);
  private readonly notices = inject(Notices);
  readonly obj = input.required<ClientObj>();
  readonly changed = output<ClientObj>();
  protected readonly can = can;
  protected readonly open = signal(false);
  protected readonly busy = signal(false);
  protected readonly query = signal('');
  protected readonly error = signal<string | null>(null);

  /** The built-in logos whose title or name contains the search, case ignored. */
  protected readonly shown = computed(() => {
    const q = this.query().trim().toLowerCase();
    return q ? APP_LOGOS.filter((l) => l.title.toLowerCase().includes(q) || l.name.includes(q)) : APP_LOGOS;
  });

  /** What the current logo is: "‹title› · built-in", "Uploaded image" or "No logo". */
  protected readonly what = computed(() => {
    const logo = this.obj().logo ?? '';
    if (logo === '') return 'No logo';
    if (logo === 'upload') return 'Uploaded image';
    return `${APP_LOGOS.find((l) => l.name === logo)?.title ?? logo} · built-in`;
  });

  protected pick(name: string, title: string): Promise<void> {
    const c = this.obj();
    const done = name ? `${c.name} now has the built-in logo ${title}.` : `${c.name} no longer has a logo.`;
    return this.apply(() => this.api.setClientLogo(c.id, name), done);
  }

  protected upload(e: Event): void {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (!IMAGE_TYPES.includes(file.type)) {
      this.error.set('Choose a PNG, JPEG or WebP image.');
      return;
    }
    const c = this.obj();
    void this.apply(() => this.api.uploadClientLogo(c.id, file), `Uploaded a logo for ${c.name}.`);
  }

  /** One logo write; the client it answers with replaces the editor's. The panel stays open. */
  private async apply(op: () => Promise<ClientObj>, done: string): Promise<void> {
    this.notices.clear();
    this.busy.set(true);
    this.error.set(null);
    try {
      this.changed.emit(await op());
      this.notices.say(done);
    } catch (err) {
      this.error.set(apiError(err).message);
    } finally {
      this.busy.set(false);
    }
  }
}
