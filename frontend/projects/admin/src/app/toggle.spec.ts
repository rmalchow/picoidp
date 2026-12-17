import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Toggle } from '@idp/shared';

@Component({ imports: [Toggle], template: `<kit-toggle [checked]="on()" (changed)="on.set($event)">Enabled</kit-toggle>` })
class Host {
  readonly on = signal(false);
}

describe('Toggle', () => {
  it('is a labelled native switch reporting its state', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const input = (fixture.nativeElement as HTMLElement).querySelector('input')!;
    expect(input.type).toBe('checkbox');
    expect(input.getAttribute('role')).toBe('switch');
    expect(input.closest('label')!.textContent).toContain('Enabled');
    input.click();
    fixture.detectChanges();
    expect(fixture.componentInstance.on()).toBe(true);
    expect(input.checked).toBe(true);
  });
});
