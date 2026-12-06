import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { AdminApi } from './admin-api';

describe('AdminApi', () => {
  it('asks "creates anywhere" once per session, anew after the session is loaded again', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const api = TestBed.inject(AdminApi);
    const http = TestBed.inject(HttpTestingController);
    const ask = async (total: number) => {
      const answer = api.createsAnywhere();
      http.expectOne((r) => r.url === '/api/search' && r.params.get('permission') === 'create' && r.params.get('limit') === '0').flush({ items: [], next: null, total });
      return answer;
    };
    expect(await ask(0)).toBe(false);
    expect(await api.createsAnywhere()).toBe(false); // cached: no request
    const session = api.loadSession();
    http.expectOne('/api/session').flush({ user: { id: 'b' }, roots: [], profile_url: '', version: 'dev' });
    await session;
    expect(await ask(1)).toBe(true);
    http.verify();
  });

  it('sends a query object as parameters: kinds as kind, ids as id, true as 1, limit 0 kept, empty left out', () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    const api = TestBed.inject(AdminApi);
    void api.search('', { kinds: ['user', 'group'], ids: ['a'], inactive: true, awaiting: false, member: 'g', limit: 0 });
    const req = TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/search');
    expect(req.request.params.toString()).toBe('kind=user&kind=group&id=a&inactive=1&member=g&limit=0');
  });
});
