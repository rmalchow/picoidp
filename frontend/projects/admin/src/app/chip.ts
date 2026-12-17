import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { AppLogo, Avatar, Icon } from '@idp/shared';
import type { Kind, PathRef, Ref } from './admin-api';
import { type Key, T, t } from './i18n';
import { KIND_ICON, can, day, displayName } from './rules';

export type ChipSize = 'list' | 'compact' | 'inline';

/** A status mark at the end of a chip's first line. */
export interface Mark {
  text: string;
  tone: 'bad' | 'warn' | 'muted';
}

/** The chip's marks for obj: deleted, disabled, expired, expiring (design Decision 3). */
export function marksOf(o: Ref): Mark[] {
  if (o.deleted) return [{ text: t('admin.chip.deleted'), tone: 'muted' }];
  if (o.kind !== 'user' && o.kind !== undefined) return [];
  if (o.enabled === false) return [{ text: t('admin.chip.disabled'), tone: 'bad' }];
  // Pending, not dead: warn does not dim the row (self-signup design Decision 15).
  if (o.approved_at === null) return [{ text: t('admin.chip.awaiting'), tone: 'warn' }];
  if (o.expires_at && o.active === false) return [{ text: t('admin.chip.expired', { date: day(o.expires_at) }), tone: 'bad' }];
  if (o.expires_at) return [{ text: t('admin.chip.expires', { date: day(o.expires_at) }), tone: 'warn' }];
  return [];
}

/**
 * <idp-chip [obj]="…" size="compact" />: names a directory object everywhere in the app (design
 * Decision 3). The avatar, a client's logo or the generic application icon, or the kind's icon; the
 * name (a link only when the caller can read it) with a user's email and the state marks; the
 * folders above it, from the root folder (none for an unreadable reference); in lists the display
 * name or description. Styles: `styles.css` (.kit-chip).
 */
@Component({
  selector: 'idp-chip',
  imports: [AppLogo, Avatar, Icon, RouterLink, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class]': '"kit-chip kit-chip-" + size() + " k-" + kind()',
    '[class.is-inactive]': 'dim()',
    '[class.kit-row-chip]': 'true',
  },
  template: `
    <span class="visually-hidden">{{ kindWord() | t }}: </span>
    <span class="kit-chip-ico" aria-hidden="true">
      @if (kind() === 'user' && size() !== 'inline') {
        <kit-avatar [name]="obj().display_name || name()" [src]="obj().avatar_url ?? null" />
      } @else if (kind() === 'client') {
        <kit-app-logo [src]="obj().logo_url ?? null" />
      } @else {
        <kit-icon [name]="icon()" />
      }
    </span>
    <span class="kit-chip-body">
      <span class="kit-chip-l1">
        @if (linked()) {
          <a class="kit-chip-name" [routerLink]="['/objects', obj().id, 'attributes']">{{ name() }}</a>
        } @else {
          <span class="kit-chip-name" [attr.title]="unreadable() ? ('admin.chip.unreadable' | t) : null">{{ name() }}</span>
        }
        @if (size() === 'compact' && obj().email) { <span class="kit-chip-email">{{ obj().email }}</span> }
        @for (m of shownMarks(); track m.text) {
          <span class="kit-pill" [class]="'pill ' + m.tone">
            @if (m.tone === 'warn') { <kit-icon name="clock" /> }
            {{ m.text }}
          </span>
        }
        @if (nameless()) { <span class="kit-pill muted">{{ 'admin.chip.not_readable' | t }}</span> }
        <ng-content />
      </span>
      @if (pathShown(); as path) {
        <span class="kit-chip-path">
          @for (f of path; track f.id; let last = $last) {
            @if (link()) {
              <a [routerLink]="['/objects', f.id, 'attributes']">{{ folderName(f) }}</a>
            } @else {
              <span>{{ folderName(f) }}</span>
            }
            @if (!last) { <span class="sep" aria-hidden="true"> › </span> }
          }
        </span>
      }
      @if (size() === 'list' && kind() !== 'folder') {
        @if (line3()) { <span class="kit-chip-l3">{{ line3() }}</span> } @else { <span class="kit-chip-l3 none">{{ none() | t }}</span> }
      }
    </span>
  `,
})
export class Chip {
  /** A full object or a reference. */
  readonly obj = input.required<Ref>();
  readonly size = input<ChipSize>('compact');
  /** False: plain text even when readable (audit details). */
  readonly link = input(true);
  readonly showPath = input(true);
  /** The kind when the reference does not carry one (audit details). */
  readonly kindHint = input<Kind>('user');
  /** False: the caller shows the state marks elsewhere (list rows). */
  readonly showMarks = input(true);

  protected readonly kind = computed<Kind>(() => this.obj().kind ?? this.kindHint());
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  /** The kind for a screen reader, in lower case as in a sentence. */
  protected readonly kindWord = computed<Key>(() => `admin.chip.kind_${this.kind()}` as const);
  /** In lists a user is named by the display name; the username goes to the line below. */
  protected readonly name = computed(() => {
    const o = this.obj();
    if (this.size() === 'list' && this.kind() === 'user' && o.display_name) return o.display_name;
    return displayName({ name: o.name ?? o.id.slice(0, 8), kind: this.kind() });
  });
  protected readonly unreadable = computed(() => !this.obj().deleted && !can(this.obj(), 'read'));
  /** A reference by id and kind alone (a mapping row's side the caller cannot read): no name to show. */
  protected readonly nameless = computed(() => this.unreadable() && this.obj().name === undefined);
  protected readonly linked = computed(() => this.link() && !this.obj().deleted && can(this.obj(), 'read'));
  protected readonly marks = computed(() => marksOf(this.obj()));
  protected readonly shownMarks = computed(() => (this.showMarks() ? this.marks() : []));
  protected readonly dim = computed(() => this.marks().some((m) => m.tone === 'bad' || m.tone === 'muted'));
  protected readonly pathShown = computed<PathRef[] | null>(() => {
    const p = this.obj().path;
    return this.showPath() && this.size() !== 'inline' && p?.length ? p : null;
  });
  protected readonly line3 = computed(() => {
    const o = this.obj();
    if (this.kind() === 'user') return [o.display_name ? o.name : '', o.email].filter(Boolean).join(' · ');
    return this.kind() === 'group' ? o.description : o.display_name;
  });
  protected readonly none = computed<Key>(() => (this.kind() === 'group' ? 'admin.chip.no_description' : 'admin.chip.no_display_name'));

  protected folderName(f: PathRef): string {
    return displayName({ name: f.name, kind: 'folder' });
  }
}
