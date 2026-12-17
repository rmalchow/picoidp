import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * A grid's column heads: one row of caps labels above the rows, as wide as the grid (`subgrid`). Each label takes
 * one column; an empty string leaves its column blank (an action column has no head). Its own rhythm: the same
 * space above and below, so the labels sit centred between the line above and the first row.
 */
@Component({
  selector: 'kit-column-head',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'row', class: 'kit-column-head' },
  template: `
    @for (label of labels(); track $index) {
      <span role="columnheader">{{ label }}</span>
    }
  `,
  styles: `
    :host {
      display: grid;
      grid-column: 1 / -1;
      grid-template-columns: subgrid;
      align-items: center;
      padding: var(--space-3) var(--space-5);
      font-size: var(--font-size-xs);
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
      color: var(--color-text-muted);
    }
  `,
})
export class ColumnHead {
  /** One label per column, already translated; '' for a column without a head. */
  readonly labels = input.required<string[]>();
}
