import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Avatar, Icon, type IconName } from '@pico/pico-uikit';
import { type Kind, type Ref } from './admin-api';
import { MARK_WORDS, type Mark, displayName, marksOf, unverified } from './rules';
import { t } from '../i18n/messages';

/** The icon of each kind of object. A user shows its avatar instead. */
export const KIND_ICONS = { folder: 'folder', user: 'user', group: 'users', client: 'app' } satisfies Record<Kind, IconName>;

/** What the chip shows: an object's reference, a listed object, or only the id and kind of one the caller cannot read. */
export type ChipObj = Ref & { kind: Kind };

/**
 * One object as a chip, the same in every list and in a folder's contents, for every kind: the icon or avatar, the name
 * linking to the object's page, its status pills after the name, and, in the full size, the second
 * line (a user's username and email, a group's description, a client's display name). The compact size keeps the icon
 * and the name only: a picked value in a field, where the status pills would be noise.
 */
@Component({
  selector: 'idp-object-chip',
  imports: [Avatar, Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="kit-chip kit-k-{{ obj().kind }}" [class.kit-chip-compact]="size() === 'compact'">
      <span class="kit-chip-ico" aria-hidden="true">
        @if (obj().kind === 'user') { <kit-avatar [name]="obj().display_name || obj().name || ''" [src]="obj().avatar_url ?? null" size="sm" /> }
        @else { <kit-icon [name]="icon()" /> }
      </span>
      <span class="kit-chip-body">
        <span class="kit-chip-name"><a [routerLink]="['/objects', obj().id, 'attributes']">{{ label() }}</a>
          @if (size() === 'full') {
            <span class="idp-pills">
              @for (m of marks(); track m.text) {
                <span class="kit-pill" [class.bad]="m.tone === 'bad'" [class.warn]="m.tone === 'warn'">{{ m.text }}</span>
              }
              @if (unverified(obj())) { <span class="kit-pill warn">{{ t('admin.rules.unverified') }}</span> }
            </span>
          }
        </span>
        @if (size() === 'full') {
          @if (sub(); as line) {
            <span class="kit-chip-path">{{ line }}</span>
          } @else if (noDescription()) {
            <span class="kit-chip-path"><em>{{ t('admin.common.no_description') }}</em></span>
          }
        }
      </span>
    </span>
  `,
  styles: `
    /* Inline, after the name: a block-level flex box would start a line of its own. */
    .idp-pills { display: inline-flex; flex-wrap: wrap; gap: var(--space-1); margin-left: var(--space-2); vertical-align: middle; }
  `,
})
export class ObjectChip {
  readonly obj = input.required<ChipObj>();
  /** "full": the name, pills and second line, as in a list. "compact": the icon and the name only. */
  readonly size = input<'full' | 'compact'>('full');

  protected readonly t = t;
  protected readonly icon = computed(() => KIND_ICONS[this.obj().kind]);
  protected readonly label = computed(() => {
    const o = this.obj();
    return o.kind === 'user' && o.display_name ? o.display_name : displayName(o);
  });
  protected readonly sub = computed(() => {
    const o = this.obj();
    if (o.kind === 'user') return [o.name, o.email].filter(Boolean).join(' · ');
    if (o.kind === 'group' || o.kind === 'folder') return o.description ?? '';
    if (o.kind === 'client') return o.display_name ?? '';
    return '';
  });
  /** A folder or group with no description: the chip says so, in italics. */
  protected readonly noDescription = computed(() => {
    const o = this.obj();
    return (o.kind === 'group' || o.kind === 'folder') && !o.description;
  });
  protected readonly marks = computed<Mark[]>(() => marksOf(this.obj(), MARK_WORDS));

  protected unverified(o: Ref): boolean {
    return unverified(o);
  }

}
