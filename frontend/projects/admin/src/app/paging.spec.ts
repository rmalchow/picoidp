import { HttpErrorResponse } from '@angular/common/http';
import type { Page } from './admin-api';
import { PAGE_SIZE, Paging } from '@idp/shared';

const pages: Record<string, Page<string>> = {
  '': { items: ['a', 'b'], next: 'b', total: 5 },
  b: { items: ['c', 'd'], next: 'd', total: 5 },
  d: { items: ['e'], next: null, total: 5 },
};

describe('Paging', () => {
  it('pages forward and back by cursor, one page at a time', async () => {
    const fetch = vi.fn(async (c: string | undefined, _n: number) => pages[c ?? '']);
    const p = new Paging<string>();
    await p.load(fetch);
    expect([p.page(), p.hasPrev(), p.hasNext()]).toEqual([1, false, true]);
    await p.forward();
    await p.forward();
    expect(p.items()).toEqual(['e']);
    expect([p.page(), p.hasPrev(), p.hasNext()]).toEqual([3, true, false]);
    await p.forward(); // no next page: nothing happens
    await p.prev();
    expect(p.items()).toEqual(['c', 'd']);
    expect(p.page()).toBe(2);
    expect(fetch.mock.calls.map((c) => c[0])).toEqual([undefined, 'b', 'd', 'b']);
    expect(p.total()).toBe(5);
  });

  it('fetches with the page size; a new size starts over at page 1', async () => {
    const fetch = vi.fn(async (c: string | undefined, _n: number) => pages[c ?? '']);
    const p = new Paging<string>();
    await p.load(fetch);
    await p.forward();
    await p.resize(10);
    expect(p.page()).toBe(1);
    expect(fetch.mock.calls.map((c) => [c[0], c[1]])).toEqual([[undefined, PAGE_SIZE], ['b', PAGE_SIZE], [undefined, 10]]);
  });

  it('restarts from the first page when the cursor is refused', async () => {
    const fetch = vi.fn(async (c: string | undefined) => {
      if (c === 'gone') throw new HttpErrorResponse({ status: 400, error: { error: 'bad_request', message: 'x', field: 'after' } });
      return { items: ['a'], next: c ? null : 'gone', total: 1 };
    });
    const p = new Paging<string>();
    await p.load(fetch);
    await p.forward();
    expect(fetch.mock.calls.map((c) => c[0])).toEqual([undefined, 'gone', undefined]);
    expect(p.items()).toEqual(['a']);
    expect(p.page()).toBe(1);
    expect(p.error()).toBeNull();
  });

  it('goes back a page when a reload finds the current one emptied', async () => {
    let gone = false;
    const p = new Paging<string>();
    await p.load(async (c) => (c ? { items: gone ? [] : ['b'], next: null } : { items: ['a'], next: 'a' }));
    await p.forward();
    gone = true;
    await p.reload();
    expect([p.page(), p.items()]).toEqual([1, ['a']]);
  });

  it('keeps the shown items during a load and replaces them when the answer arrives', async () => {
    const p = new Paging<string>();
    await p.load(async () => ({ items: ['a'], next: 'a', total: 3 }));
    let release!: (v: Page<string>) => void;
    const pending = p.load(() => new Promise<Page<string>>((r) => (release = r)));
    expect([p.items(), p.loading(), p.page(), p.total()]).toEqual([['a'], true, 1, 3]);
    release({ items: ['b'], next: null, total: 1 });
    await pending;
    expect([p.items(), p.loading(), p.total(), p.hasNext()]).toEqual([['b'], false, 1, false]);
  });

  it('clears the items when a load fails, and reports the error', async () => {
    const p = new Paging<string>();
    await p.load(async () => ({ items: ['a'], next: null, total: 1 }));
    await p.load(async () => {
      throw new Error('down');
    });
    expect([p.items(), p.total(), p.loading()]).toEqual([[], null, false]);
    expect(p.error()).toBeInstanceOf(Error);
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
