import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { ClientObj, Principal } from './admin-api';
import { ClientEditor } from './client-editor';

const client = (principals: Principal[]) =>
  ({
    id: 'wiki', kind: 'client', name: 'wiki', client_id: 'wiki', display_name: 'Wiki', confidential: false,
    folder_id: null, permissions: ['read', 'write'], created_at: '', updated_at: '', redirect_uris: [],
    post_logout_redirect_uris: [], grant_types: ['authorization_code'], launch_url: '', groups_claim: 'client',
    groups_format: 'name', access_token_ttl: null, online_ttl: null, offline_idle_ttl: null, offline_max_ttl: null,
    principals,
  }) as ClientObj;

function render(obj: ClientObj): HTMLElement {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  const fixture = TestBed.createComponent(ClientEditor);
  fixture.componentRef.setInput('obj', obj);
  fixture.detectChanges();
  return fixture.nativeElement as HTMLElement;
}

describe('ClientEditor', () => {
  it('lists a folder with the folders above it', () => {
    const el = render(
      client([
        { id: 'eng', kind: 'folder', name: 'engineering', path: [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }] },
        { id: 'editors', kind: 'group', name: 'wiki-editors' },
      ]),
    );
    const rows = [...el.querySelectorAll('.adm-list li')].map((li) => li.textContent!.replace(/\s+/g, ' ').trim());
    expect(rows[0]).toContain('engineering');
    expect(rows[0]).toContain('/ › staff');
    expect(rows[1]).toContain('wiki-editors');
    expect(el.textContent).toContain('Who may sign in');
  });

  it('says that nobody may sign in to a client without principals', () => {
    const el = render(client([]));
    expect(el.querySelector('.adm-list')!.textContent).toContain('Nobody may sign in. Add a user, group or folder.');
  });
});
