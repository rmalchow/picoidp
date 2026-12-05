import { ChangeDetectionStrategy, Component, ElementRef, inject, input, output, signal } from '@angular/core';
import { Icon } from '@idp/kit';
import type { DirObject, Permission, Ref } from './admin-api';
import { Chip } from './chip';
import { Picker } from './picker';

/**
 * <idp-folder-field>: one folder as a form field. Empty, it is a search field reading "No folder
 * selected" whose results (folders only, floating, no tree) open on focus; set, it shows the folder in
 * the same box with × to clear it, and a click on the box searches for another. `readonly`: the same
 * box showing the folder, or `placeholder` without one, with nothing to click (a value shown, not
 * edited, in the place and size the field takes while editing).
 */
@Component({
  selector: 'idp-folder-field',
  imports: [Chip, Icon, Picker],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(focusout)': 'out($event)', '(document:pointerdown)': 'pointer($event)', '(keydown.escape)': 'searching.set(false)' },
  template: `
    @if (readonly()) {
      <div class="box ro" role="group" [attr.aria-label]="label() + ': ' + (value()?.name ?? placeholder())">
        @if (value(); as v) { <idp-chip [obj]="v" size="inline" kindHint="folder" [link]="false" /> }
        @else { <span class="empty">{{ placeholder() }}</span> }
      </div>
    } @else if (value(); as v) {
      @if (!searching()) {
        <div class="box" role="button" tabindex="0" [attr.aria-label]="label() + ': ' + v.name + '. Change'" (click)="searching.set(true)" (keydown.enter)="searching.set(true)">
          <idp-chip [obj]="v" size="inline" kindHint="folder" [link]="false" />
          <span class="grow"></span>
          <button type="button" class="icon-btn" [attr.aria-label]="'Clear ' + label()" title="Clear" (click)="$event.stopPropagation(); cleared.emit()"><idp-icon name="x" /></button>
        </div>
      } @else {
        <idp-picker [label]="label()" placeholder="Search folders…" [kinds]="['folder']" [need]="need()" [refusal]="refusal()" [browsable]="false" [autofocus]="true" (picked)="pick($event)" />
      }
    } @else {
      <idp-picker [label]="label()" [placeholder]="placeholder()" [kinds]="['folder']" [need]="need()" [refusal]="refusal()" [browsable]="false" (picked)="pick($event)" />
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
    .empty { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .box:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 1px; }
    .grow { flex: 1; }
    .icon-btn { width: 1.5rem; height: 1.5rem; min-height: 0; }
  `,
})
export class FolderField {
  readonly value = input<Ref | null>(null);
  readonly label = input('Folder');
  readonly need = input<Permission>('read');
  readonly refusal = input('You may not pick this folder');
  readonly readonly = input(false);
  readonly placeholder = input('No folder selected');
  readonly picked = output<DirObject>();
  readonly cleared = output<void>();
  /** Searching for another folder while one is set; ends with a pick or when focus leaves. */
  protected readonly searching = signal(false);

  protected pick(o: DirObject): void {
    this.searching.set(false);
    this.picked.emit(o);
  }

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  /** Tab away: a focus loss to nowhere (the box giving way to the search) is left to the pointer. */
  protected out(e: FocusEvent): void {
    const to = e.relatedTarget as Node | null;
    if (to && !this.host.contains(to)) this.searching.set(false);
  }

  protected pointer(e: Event): void {
    if (this.searching() && !this.host.contains(e.target as Node)) this.searching.set(false);
  }
}
