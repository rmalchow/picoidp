import { ChangeDetectionStrategy, Component, ElementRef, effect, inject, input } from '@angular/core';
import { createElement } from 'lucide';
import { ICONS, type IconName } from './icons';

/** <idp-icon name="delete" />: a lucide icon at the size and colour of the surrounding text, decorative unless labelled. */
@Component({
  selector: 'idp-icon',
  template: '',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[attr.aria-hidden]': 'label() ? null : "true"',
    '[attr.role]': 'label() ? "img" : null',
    '[attr.aria-label]': 'label() || null',
  },
  styles: `
    :host { display: inline-flex; flex: none; width: 1.1em; height: 1.1em; vertical-align: -0.15em; }
    :host ::ng-deep svg { width: 100%; height: 100%; stroke: currentColor; }
  `,
})
export class Icon {
  readonly name = input.required<IconName>();
  readonly label = input<string>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  constructor() {
    effect(() => {
      const svg = createElement(ICONS[this.name()], { 'stroke-width': 2, 'aria-hidden': 'true', focusable: 'false' });
      this.host.replaceChildren(svg);
    });
  }
}
