import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { ThemeEditor } from '../tools/theme-editor';
import { type ClientObj } from './admin-api';
import { can } from './rules';

/**
 * The client's Theming tab: its login theme, one card (the tools' theme editor for this client: its own values over the
 * default theme's). The app icon is on the General tab, with the client's other attributes.
 */
@Component({
  selector: 'idp-object-client-appearance',
  imports: [ThemeEditor],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <idp-theme-editor [clientId]="obj().id" [editable]="canWrite()" />
  `,
})
export class ObjectClientAppearance {
  /** The client shown, from its page. */
  readonly obj = input.required<ClientObj>();

  protected readonly canWrite = computed(() => can(this.obj(), 'write'));
}
