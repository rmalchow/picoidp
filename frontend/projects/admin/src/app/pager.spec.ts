import { TestBed } from '@angular/core/testing';
import { Pager } from './pager';
import { Paging } from './paging';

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
  it('on the only page: both steps disabled, both neighbour slots kept but hidden', async () => {
    const { el, btn } = await setup(() => null);
    expect(btn('Previous page').disabled).toBe(true);
    expect(btn('Next page').disabled).toBe(true);
    const slots = [...el.querySelectorAll('.num')];
    expect(slots.length).toBe(3); // previous, current, next: always present
    expect(slots[0].classList).toContain('void');
    expect(slots[2].classList).toContain('void');
    const cur = el.querySelector('[aria-current=page]')!;
    expect(cur.tagName).toBe('SPAN');
    expect(cur.textContent?.trim()).toBe('1');
  });

  it('pages forward and back, naming the neighbour pages', async () => {
    const { el, btn, settle } = await setup((c) => (c ? null : 'p1'));
    expect(btn('Previous page').disabled).toBe(true);
    expect(btn('Page 2').textContent?.trim()).toBe('2');
    btn('Next page').click();
    await settle();
    expect(el.querySelector('[aria-current=page]')!.textContent?.trim()).toBe('2');
    expect(btn('Next page').disabled).toBe(true);
    expect(btn('Page 3').classList).toContain('void');
    expect(btn('Page 1').disabled).toBe(false);
    btn('Page 1').click();
    await settle();
    expect(el.querySelector('[aria-current=page]')!.textContent?.trim()).toBe('1');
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
