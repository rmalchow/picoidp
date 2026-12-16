import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Component } from '@angular/core';
import { Notices } from './notices';

@Component({ template: '' })
class Blank {}

describe('Notices', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', component: Blank }])] }));

  it('clears on navigation and on the next action', async () => {
    const n = TestBed.inject(Notices);
    const router = TestBed.inject(Router);
    n.say('Created eng-admins.');
    await router.navigateByUrl('/objects/x/access');
    expect(n.message()).toBeNull();
    n.say('Granted read.');
    n.clear();
    expect(n.message()).toBeNull();
  });

  it('carries a notice over exactly one navigation', async () => {
    const n = TestBed.inject(Notices);
    const router = TestBed.inject(Router);
    n.carry('Created alice.');
    await router.navigateByUrl('/objects/alice/attributes');
    expect(n.message()).toBe('Created alice.');
    await router.navigateByUrl('/objects/alice/access');
    expect(n.message()).toBeNull();
  });
});

describe('Notices persistence', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
  });
  afterEach(() => vi.useRealTimers());

  it('stays until dismissed, never on a timer (D13)', () => {
    const n = TestBed.inject(Notices);
    n.say('Saved.');
    vi.advanceTimersByTime(60_000);
    expect(n.message()).toBe('Saved.');
    n.clear();
    expect(n.message()).toBeNull();
  });
});
