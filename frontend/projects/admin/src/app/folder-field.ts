import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { Dismiss, Icon } from '@idp/shared';
import type { ListObj, Permission, Ref } from './admin-api';
import { Chip } from './chip';
import { T, t } from './i18n';
import { Picker } from './picker';

/**
 * <idp-folder-field>: one folder as a form field. Empty, it is a search field reading "No folder
 * selected" whose results (folders only, floating, no tree) open on focus; set, it shows the folder in
 * the same box with × to clear it, and a click on the box searches for another. `readonly`: the same
 * box showing the folder, or `placeholder` without one, with nothing to click (a value shown, not
 * edited, in the place and size the field takes while editing). A click outside, Escape or Tab away ends a search (Dismiss).
 */
@Component({
  selector: 'idp-folder-field',
  imports: [Chip, Icon, Picker, T],
  changeDetection: ChangeDetectionStrategy.OnPush,
  hostDirectives: [Dismiss],
  template: `
    @if (readonly()) {
      <div class="box ro" role="group" [attr.aria-label]="'admin.ffield.value' | t: { label: shownLabel(), value: value()?.name ?? shownPlaceholder() }">
        @if (value(); as v) { <idp-chip [obj]="v" size="inline" kindHint="folder" [link]="false" /> }
        @else { <span class="kit-empty">{{ shownPlaceholder() }}</span> }
      </div>
    } @else if (value(); as v) {
      @if (!searching()) {
        <div class="box" role="button" tabindex="0" [attr.aria-label]="'admin.ffield.change' | t: { label: shownLabel(), value: v.name ?? '' }" (click)="searching.set(true)" (keydown.enter)="searching.set(true)">
          <idp-chip [obj]="v" size="inline" kindHint="folder" [link]="false" />
          <span class="grow"></span>
          <button type="button" class="kit-btn icon" [attr.aria-label]="'admin.ffield.clear' | t: { label: shownLabel() }" [title]="'admin.ffield.clear_title' | t" (click)="$event.stopPropagation(); cleared.emit()"><kit-icon name="x" /></button>
        </div>
      } @else {
        <idp-picker [label]="shownLabel()" [placeholder]="'admin.ffield.search' | t" [kinds]="['folder']" [need]="need()" [refusal]="refusal()" [browsable]="false" [autofocus]="true" (picked)="pick($event)" />
      }
    } @else {
      <idp-picker [label]="shownLabel()" [placeholder]="shownPlaceholder()" [kinds]="['folder']" [need]="need()" [refusal]="refusal()" [browsable]="false" (picked)="pick($event)" />
    }
  `,
  styles: `
    :host { display: block; max-width: 28rem; }
    .box {
      display: flex; align-items: center; gap: var(--space-2); box-sizing: border-box; height: var(--control-height);
      padding: 0 var(--space-1) 0 var(--space-3); border: 1px solid var(--color-border); border-radius: var(--radius-pill);
      background: var(--color-surface-sunken); cursor: text;
    }
    .box.ro { cursor: default; padding-right: var(--space-3); }
    .kit-empty { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .box:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 1px; }
    .grow { flex: 1; }
    .kit-btn.icon { width: 1.5rem; height: 1.5rem; min-height: 0; }
  `,
})
export class FolderField {
  readonly value = input<Ref | null>(null);
  /** The field's name; "Folder" when unset. */
  readonly label = input('');
  readonly need = input<Permission>('read');
  /** Tooltip of a folder lacking `need`; the picker's own when unset. */
  readonly refusal = input('');
  readonly readonly = input(false);
  /** Shown without a folder; "No folder selected" when unset. */
  readonly placeholder = input('');
  readonly picked = output<ListObj>();
  readonly cleared = output<void>();
  /** Searching for another folder while one is set; ends with a pick or when focus leaves. */
  protected readonly searching = signal(false);

  constructor() {
    inject(Dismiss).dismissed.subscribe(() => this.searching.set(false));
  }

  protected shownLabel(): string {
    return this.label() || t('admin.kind.folder');
  }

  protected shownPlaceholder(): string {
    return this.placeholder() || t('admin.ffield.none');
  }

  protected pick(o: ListObj): void {
    this.searching.set(false);
    this.picked.emit(o);
  }
}
