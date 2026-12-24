import { ChangeDetectionStrategy, Component, OnInit, inject, signal, computed } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Icon, PageHead } from '@pico/pico-uikit';
import { AuditList } from './audit-list';
import { LineChart, type ChartLine } from './line-chart';
import { figureLines } from './stats-page';
import { KINDS, displayName, holdsWholeDirectory, total } from './rules';
import { type Kind, type Root, type Session, type Statistics, ToolsApi } from './tools-api';
import { t } from '../i18n/messages';
import { kt } from '@idp/i18n/kit';

/** Each kind's word: a counted text, singular for one and plural for the rest. */
const KIND_WORDS = {
  user: 'admin.overview.kind_user',
  group: 'admin.overview.kind_group',
  client: 'admin.overview.kind_client',
  folder: 'admin.overview.kind_folder',
} as const;

/**
 * The Overview: what waits for the caller's approval, the caller's access (the session's roots and their
 * permissions), the directory's counts, and for whoever holds admin on the root folder the sign-in figures and the
 * latest audit events. The counts are each kind's default listing (active users only), folders without the ones
 * above the caller's roots.
 */
@Component({
  selector: 'idp-overview',
  imports: [AuditList, Icon, LineChart, PageHead, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <kit-page-head>
      <div class="kit-page-heading"><h1>{{ t('admin.nav.overview') }}</h1></div>
      @if (session(); as s) {
        <p class="kit-page-sub">{{ t('admin.overview.signed_in_as') }} <strong>{{ s.user.display_name || s.user.username }}</strong></p>
      }
    </kit-page-head>

    @if (session(); as s) {
      @if (!s.roots.length) {
        <div class="kit-card kit-empty"><div class="kit-card-body-padded">
          <span class="kit-big-ico kit-k-folder" aria-hidden="true"><kit-icon name="lock" /></span>
          <p>{{ t('admin.overview.no_access') }}</p>
          <a class="kit-btn" [href]="s.profile_url"><kit-icon name="user" /> {{ kt('menu.profile') }}</a>
        </div></div>
      } @else {
        <div class="kit-stack overview-cards">
          @if (waiting() > 0) {
            <section class="kit-card">
              <div class="kit-card-body-padded pending">
                <span class="kit-big-ico kit-plain" aria-hidden="true"><kit-icon name="inbox" /></span>
                <p>{{ waitingText() }}</p>
                <a routerLink="/approvals" class="kit-btn">{{ t('admin.overview.review_approvals') }} <kit-icon name="arrow-right" /></a>
              </div>
            </section>
          }

          <div class="kit-tiles">
            @for (k of kinds; track k) {
              <a class="kit-tile" [routerLink]="'/' + plural(k)">
                <span class="kit-tile-title">{{ counts()[k] ?? '–' }}</span>
                <span class="kit-tile-note">{{ kindWord(k, counts()[k]) }}</span>
              </a>
            }
          </div>

          @if (full()) {
            @if (stats(); as st) {
              <section class="kit-card">
                <div class="kit-card-head">
                  <div class="kit-bar-start"><h2>{{ t('admin.overview.sign_ins_24h') }}</h2></div>
                  <div class="kit-bar-end"><a routerLink="/statistics" class="kit-btn ghost">{{ t('admin.stats.details') }} <kit-icon name="arrow-right" /></a></div>
                </div>
                <div class="kit-card-body-padded">
                  <div class="figures">
                    @for (l of lines(st); track l.label) {
                      <div class="fig"><span class="n" [style.color]="l.color">{{ sum(l.values) }}</span><span class="l">{{ l.label }}</span></div>
                    }
                  </div>
                  <idp-line-chart [lines]="lines(st)" [from]="st.from" bucket="hour" [height]="64" />
                </div>
              </section>
            }
            <section class="kit-card">
              <div class="kit-card-head">
                <div class="kit-bar-start"><h2>{{ t('admin.overview.recent_events') }}</h2></div>
                <div class="kit-bar-end"><a routerLink="/audit" class="kit-btn ghost">{{ t('admin.overview.open_audit') }} <kit-icon name="arrow-right" /></a></div>
              </div>
              <div class="kit-card-body">
                <idp-audit-list [limit]="8" [paged]="false" />
              </div>
            </section>
          }
        </div>
      }
    }
  `,
  styles: `
    /* The header's own margin is the only space between the divider and the first card: the stack gap above this block is cancelled. */
    .overview-cards { margin-top: calc(-1 * var(--section-gap)); }
    .pending { display: flex; align-items: center; gap: var(--space-3); flex-wrap: wrap; }
    .pending p { margin: 0; flex: 1 1 14rem; }
    .figures { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-4); margin-bottom: var(--space-4); }
    .fig { display: flex; flex-direction: column; }
    .n { font-size: var(--font-size-2xl); font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; }
    .l { color: var(--color-text-muted); font-size: var(--font-size-s); }
    @media (max-width: 48rem) { .figures { grid-template-columns: 1fr 1fr; } }
  `,
})
export class Overview implements OnInit {
  private readonly api = inject(ToolsApi);
  protected readonly t = t;
  protected readonly kt = kt;
  protected readonly kinds = KINDS;
  protected readonly session = signal<Session | null>(null);
  protected readonly counts = signal<Partial<Record<Kind, number>>>({});
  protected readonly waiting = signal(0);
  protected readonly stats = signal<Statistics | null>(null);
  protected readonly full = computed(() => holdsWholeDirectory(this.session()?.roots ?? []));
  protected readonly sum = total;
  protected readonly name = (r: Root) => displayName(r);

  ngOnInit(): void {
    this.api.session().then(
      (s) => {
        this.session.set(s);
        this.loadCounts(s.roots);
        if (holdsWholeDirectory(s.roots)) this.api.statistics().then((st) => this.stats.set(st), () => undefined);
      },
      () => undefined,
    );
    this.api.approvals().then((a) => this.waiting.set(a.signups + a.requests), () => undefined);
  }

  /** Each kind's count: its default listing, minus the folders above the caller's roots that the caller does not administer. */
  private loadCounts(roots: readonly Root[]): void {
    if (!roots.length) return;
    const above = new Set(roots.flatMap((r) => (r.path ?? []).map((p) => p.id)));
    for (const r of roots) above.delete(r.id);
    for (const kind of KINDS) {
      this.api.search('', { kinds: [kind], limit: 0 }).then(
        (p) => this.counts.update((c) => ({ ...c, [kind]: Math.max(0, (p.total ?? 0) - (kind === 'folder' ? above.size : 0)) })),
        () => undefined,
      );
    }
  }

  protected waitingText(): string {
    return t('admin.overview.requests_wait', { n: this.waiting() });
  }

  protected lines(s: Statistics): ChartLine[] {
    return figureLines(s);
  }

  protected plural(k: Kind): string {
    return k === 'folder' ? 'folders' : `${k}s`;
  }

  protected kindWord(k: Kind, n: number | undefined): string {
    return t(KIND_WORDS[k], { n: n ?? 0 });
  }
}
