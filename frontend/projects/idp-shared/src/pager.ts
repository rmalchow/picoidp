import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Pager as SharedPager, type Paging } from '@shared-ui';
import { KitT } from './messages';

/**
 * <idp-pager [paging]="…" />: the shared pager (kit-pager) with the kit's translated labels. Lists keep this selector;
 * the labels are the kit's text, so the shared component stays free of words.
 */
@Component({
  selector: 'idp-pager',
  imports: [SharedPager, KitT],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-pager-host' },
  template: `
    <kit-pager [paging]="paging()" [label]="'pager.label' | t" [sizeLabel]="'pager.size' | t"
      [prevLabel]="'pager.prev' | t" [nextLabel]="'pager.next' | t" />
  `,
})
export class Pager {
  readonly paging = input.required<Paging<unknown>>();
}
