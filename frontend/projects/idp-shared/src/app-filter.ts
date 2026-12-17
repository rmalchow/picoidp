import { ChangeDetectionStrategy, Component, input, model } from '@angular/core';
import { Icon, SearchKey } from '@shared-ui';
import { KitT } from './messages';

let next = 0;

/**
 * <idp-app-filter [(query)]="q" [shortcut]="true" />: the text field filtering a list of applications in the
 * browser (the caller passes its text to the list, see shared-ui AppTiles). Escape clears it; `shortcut` makes "/" focus it and shows the key.
 */
@Component({
  selector: 'idp-app-filter',
  imports: [Icon, KitT, SearchKey],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-search' },
  template: `
    <label class="visually-hidden" [for]="id">{{ 'apps.filter' | t }}</label>
    <kit-icon name="search" />
    <input [kitSearchKey]="shortcut()" [class.keyed]="shortcut()" [id]="id" type="search" [placeholder]="'apps.filter' | t" autocomplete="off" [value]="query()"
      (input)="query.set($any($event.target).value)" (keydown.escape)="clear($event)" />
    @if (shortcut()) { <kbd class="kit-key" aria-hidden="true">/</kbd> }
  `,
  styles: `
    :host { display: block; flex: 0 1 16rem; min-width: 10rem; }
    input { height: 2.25rem; }
    @media (hover: hover) { input.keyed:placeholder-shown:not(:focus) { padding-inline-end: 2.5rem; } }
  `,
})
export class AppFilter {
  readonly query = model('');
  readonly shortcut = input(false);
  protected readonly id = `app-filter-${++next}`;

  protected clear(e: Event): void {
    if (!this.query()) return;
    e.preventDefault();
    this.query.set('');
  }
}
