import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { ClientObj, Principal } from './admin-api';
import { ClientEditor } from './client-editor';

const client = (principals: Principal[], launch_url = '') =>
  ({
    id: 'wiki', kind: 'client', name: 'wiki', client_id: 'wiki', display_name: 'Wiki', confidential: false,
    folder_id: null, permissions: ['read', 'write'], created_at: '', updated_at: '', redirect_uris: [],
    post_logout_redirect_uris: [], grant_types: ['authorization_code'], launch_url, send_groups: true,
    groups_format: 'name', access_token_ttl: null, online_ttl: null, offline_idle_ttl: null, offline_max_ttl: null,
    logo: '', logo_url: null,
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
  it('lists principals as chips, a folder with the folders above it', () => {
    const el = render(
      client([
        { id: 'eng', kind: 'folder', name: 'engineering', permissions: ['read'], path: [{ id: 'root', name: '/' }, { id: 'staff', name: 'staff' }] },
        { id: 'editors', kind: 'group', name: 'wiki-editors', permissions: [] },
      ]),
    );
    const rows = [...el.querySelectorAll('li.row')].map((li) => li.textContent!.replace(/\s+/g, ' ').trim());
    expect(rows[0]).toContain('engineering');
    expect(rows[0]).toContain('Directory › staff');
    expect(rows[1]).toContain('wiki-editors');
    expect(el.querySelectorAll('li.row')[1].querySelector('a.chip-name')).toBeNull(); // unreadable: plain text
    expect(el.textContent).toContain('Who may sign in');
    expect(el.textContent).toContain('Identity and protocol');
  });

  it('says that nobody may sign in to a client without principals', () => {
    expect(render(client([])).textContent).toContain('Nobody may sign in to wiki yet.');
  });

  it('shows the launch URL as a link opening a new tab', () => {
    const a = render(client([], 'https://wiki.idp.acmealias.org/')).querySelector<HTMLAnchorElement>('a.ext')!;
    expect(a.href).toBe('https://wiki.idp.acmealias.org/');
    expect(a.target).toBe('_blank');
  });
});
