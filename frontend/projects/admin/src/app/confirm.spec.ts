import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Confirm } from './confirm';

@Component({
  imports: [Confirm],
  template: `<idp-confirm label="Decline" confirmLabel="Decline" icon="x" [iconOnly]="true" question="Decline it?" (confirmed)="done = true" />`,
})
class Host {
  done = false;
}

describe('Confirm', () => {
  const open = async () => {
    const fixture = TestBed.createComponent(Host);
    document.body.appendChild(fixture.nativeElement);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    el.querySelector<HTMLButtonElement>('button[aria-label="Decline"]')!.click();
    fixture.detectChanges();
    await fixture.whenStable();
    return { fixture, el };
  };

  it('moves the focus to Cancel when it asks', async () => {
    const { el } = await open();
    expect(el.textContent).toContain('Decline it?');
    expect(document.activeElement).toBe(el.querySelector('button.cancel'));
  });

  it('closes on Escape and gives the focus back to its button', async () => {
    const { fixture, el } = await open();
    el.querySelector('.idp-ask')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    await fixture.whenStable();
    expect(el.querySelector('.idp-ask')).toBeNull();
    expect(document.activeElement).toBe(el.querySelector('button[aria-label="Decline"]'));
    expect(fixture.componentInstance.done).toBe(false);
  });
});
