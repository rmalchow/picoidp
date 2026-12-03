import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Avatar, Icon } from '@idp/kit';
import type { Kind, PathRef, Ref } from './admin-api';
import { KIND_ICON, can, day, displayName } from './rules';

export type ChipSize = 'list' | 'compact' | 'inline';

/** A status mark at the end of a chip's first line. */
export interface Mark {
  text: string;
  tone: 'bad' | 'warn' | 'muted';
}

/** The chip's marks for obj: deleted, disabled, expired, expiring (design Decision 3). */
export function marksOf(o: Ref): Mark[] {
  if (o.deleted) return [{ text: 'Deleted', tone: 'muted' }];
  if (o.kind !== 'user' && o.kind !== undefined) return [];
  if (o.enabled === false) return [{ text: 'Disabled', tone: 'bad' }];
  if (o.expires_at && o.active === false) return [{ text: `Expired ${day(o.expires_at)}`, tone: 'bad' }];
  if (o.expires_at) return [{ text: `Expires ${day(o.expires_at)}`, tone: 'warn' }];
  return [];
}

/**
 * <idp-chip [obj]="…" size="compact" />: names a directory object everywhere in the app (design
 * Decision 3). The avatar or the kind's icon; the name (a link only when the caller can read it) with
 * a user's email and the state marks; the folders above it, from the root folder (none for an
 * unreadable reference); in lists the display name or description. Styles: `styles.scss` (.chip).
 */
@Component({
  selector: 'idp-chip',
  imports: [Avatar, Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class]': '"chip chip-" + size() + " k-" + kind()',
    '[class.off]': 'dim()',
  },
  template: `
    <span class="chip-ico" aria-hidden="true">
      @if (kind() === 'user' && size() !== 'inline') {
        <idp-avatar [name]="obj().display_name || name()" [src]="obj().avatar_url ?? null" />
      } @else {
        <idp-icon [name]="icon()" />
      }
    </span>
    <span class="chip-body">
      <span class="chip-l1">
        @if (linked()) {
          <a class="chip-name" [routerLink]="['/objects', obj().id, 'attributes']">{{ name() }}</a>
        } @else {
          <span class="chip-name" [attr.title]="obj().deleted ? null : 'You cannot open this object'">{{ name() }}</span>
        }
        @if (size() !== 'inline' && obj().email) { <span class="chip-email">{{ obj().email }}</span> }
        @for (m of marks(); track m.text) {
          <span class="pill" [class]="'pill ' + m.tone">
            @if (m.tone === 'warn') { <idp-icon name="clock" /> }
            {{ m.text }}
          </span>
        }
        <ng-content />
      </span>
      @if (pathShown(); as path) {
        <span class="chip-path">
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
        @if (line3()) { <span class="chip-l3">{{ line3() }}</span> } @else { <span class="chip-l3 none">{{ none() }}</span> }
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

  protected readonly kind = computed<Kind>(() => this.obj().kind ?? this.kindHint());
  protected readonly icon = computed(() => KIND_ICON[this.kind()]);
  protected readonly name = computed(() => displayName({ name: this.obj().name ?? this.obj().id.slice(0, 8), kind: this.kind() }));
  protected readonly linked = computed(() => this.link() && !this.obj().deleted && can(this.obj(), 'read'));
  protected readonly marks = computed(() => marksOf(this.obj()));
  protected readonly dim = computed(() => this.marks().some((m) => m.tone === 'bad' || m.tone === 'muted'));
  protected readonly pathShown = computed<PathRef[] | null>(() => {
    const p = this.obj().path;
    return this.showPath() && this.size() !== 'inline' && p?.length ? p : null;
  });
  protected readonly line3 = computed(() => {
    const o = this.obj();
    return this.kind() === 'group' ? o.description : o.display_name;
  });
  protected readonly none = computed(() => (this.kind() === 'group' ? 'no description' : 'no display name'));

  protected folderName(f: PathRef): string {
    return displayName({ name: f.name, kind: 'folder' });
  }
}
