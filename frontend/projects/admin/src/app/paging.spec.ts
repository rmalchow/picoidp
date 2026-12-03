import { HttpErrorResponse } from '@angular/common/http';
import type { Page } from './admin-api';
import { Paging } from './paging';

describe('Paging', () => {
  it('appends pages and stops at next: null', async () => {
    const pages: Record<string, Page<string>> = { '': { items: ['a', 'b'], next: 'b', total: 3 }, b: { items: ['c'], next: null, total: 3 } };
    const p = new Paging<string>();
    await p.load(async (c) => pages[c ?? '']);
    expect(p.items()).toEqual(['a', 'b']);
    await p.more();
    expect(p.items()).toEqual(['a', 'b', 'c']);
    expect(p.next()).toBeNull();
    expect(p.total()).toBe(3);
  });

  it('restarts from the first page when the cursor is refused', async () => {
    const fetch = vi.fn(async (c: string | undefined) => {
      if (c === 'gone') throw new HttpErrorResponse({ status: 400, error: { error: 'bad_request', message: 'x', field: 'after' } });
      return { items: ['a'], next: c ? null : 'gone', total: 1 };
    });
    const p = new Paging<string>();
    await p.load(fetch);
    await p.more();
    expect(fetch.mock.calls.map((c) => c[0])).toEqual([undefined, 'gone', undefined]);
    expect(p.items()).toEqual(['a']);
    expect(p.error()).toBeNull();
  });

  it('drops the answer of an earlier load', async () => {
    let release!: () => void;
    const slow = () => new Promise<Page<string>>((r) => (release = () => r({ items: ['old'], next: null })));
    const p = new Paging<string>();
    const first = p.load(slow);
    await p.load(async () => ({ items: ['new'], next: null }));
    release();
    await first;
    expect(p.items()).toEqual(['new']);
  });
});
