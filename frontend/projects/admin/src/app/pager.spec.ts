import { TestBed } from '@angular/core/testing';
import { Pager, Paging } from '@idp/shared';

async function setup(next: (c: string | undefined) => string | null) {
  const paging = new Paging<string>();
  const fetch = vi.fn(async (c: string | undefined, _n: number) => ({ items: ['x'], next: next(c), total: 3 }));
  await paging.load(fetch);
  const fixture = TestBed.createComponent(Pager);
  fixture.componentRef.setInput('paging', paging);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const btn = (label: string) => el.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!;
  const settle = async () => {
    await fixture.whenStable();
    fixture.detectChanges();
  };
  return { paging, fetch, fixture, el, btn, settle };
}

describe('Pager', () => {
  it('on the only page: both steps stay in place and are disabled; no page numbers (one-pager design, owner decision 2026-12-16)', async () => {
    const { el, btn } = await setup(() => null);
    expect(btn('Previous page').disabled).toBe(true);
    expect(btn('Next page').disabled).toBe(true);
    expect(el.querySelector('[aria-current=page]')).toBeNull();
    expect(el.querySelectorAll('button.slot').length).toBe(2);
  });

  it('pages forward and back with previous and next only', async () => {
    const { paging, btn, settle } = await setup((c) => (c ? null : 'p1'));
    expect(btn('Previous page').disabled).toBe(true);
    expect(btn('Next page').disabled).toBe(false);
    btn('Next page').click();
    await settle();
    expect(paging.page()).toBe(2);
    expect(btn('Next page').disabled).toBe(true);
    expect(btn('Previous page').disabled).toBe(false);
    btn('Previous page').click();
    await settle();
    expect(paging.page()).toBe(1);
  });

  it('offers page sizes as numbers; a change starts over at page 1', async () => {
    const { el, btn, fetch, paging, settle } = await setup((c) => (c ? null : 'p1'));
    btn('Next page').click();
    await settle();
    const select = el.querySelector('select')!;
    expect([...select.options].map((o) => o.textContent?.trim())).toEqual(['10', '25', '50', '100']);
    select.value = '50';
    select.dispatchEvent(new Event('change'));
    await settle();
    expect(paging.page()).toBe(1);
    expect(fetch.mock.lastCall).toEqual([undefined, 50]);
  });
});
