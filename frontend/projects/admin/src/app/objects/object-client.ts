import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { type ClientObj, type DirObject } from './admin-api';
import { ObjectClientPrincipals } from './object-client-principals';
import { ObjectClientSecret } from './object-client-secret';
import { can } from './rules';

/**
 * The client-only sections of the General tab, under the attributes (the identity and protocol card is
 * ObjectAttributes): the app icon, who may sign in and the secret (a confidential client with credentials). The login
 * theme is on the client's own Theming tab (ObjectClientAppearance). Each section answers with the client it changed;
 * the page holds the latest one.
 */
@Component({
  selector: 'idp-object-client',
  imports: [ObjectClientPrincipals, ObjectClientSecret],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'kit-stack' },
  template: `
    <idp-object-client-principals [obj]="obj()" (changed)="changed.emit($event)" />
    @if (obj().confidential && canCredentials()) {
      <idp-object-client-secret [obj]="obj()" />
    }
  `,
})
export class ObjectClient {
  /** The client shown, from its page. */
  readonly obj = input.required<ClientObj>();
  /** The client as a section answered it (a new logo, or who may sign in changed). */
  readonly changed = output<DirObject>();

  protected readonly canCredentials = computed(() => can(this.obj(), 'credentials'));
}
