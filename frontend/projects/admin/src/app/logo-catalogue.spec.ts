import { describe, expect, it } from 'vitest';
import { LOGOS, SPRITE } from './app-logos/catalogue';
import { dataUrl, loadCatalogue, symbols } from './logo-catalogue';

describe('logo catalogue', () => {
  it('cuts every logo out of the sprite as a standalone SVG of plain shapes', () => {
    const svgs = symbols(SPRITE);
    expect(svgs.size).toBe(LOGOS.length);
    const jellyfin = svgs.get('jellyfin')!;
    expect(jellyfin).toMatch(/^<svg xmlns="http:\/\/www\.w3\.org\/2000\/svg" viewBox="-7 -7 38 38" width="256" height="256"><circle /);
    for (const svg of svgs.values()) expect(svg).not.toMatch(/<(image|script|style|use)\b|href=|url\(/);
  });

  it('lists the logos by title with their images as data URLs', async () => {
    const all = await loadCatalogue();
    expect(all.length).toBe(LOGOS.length);
    expect(all.map((l) => l.title)).toEqual(LOGOS.map((l) => l.title));
    const ha = all.find((l) => l.name === 'homeassistant')!;
    expect(ha.title).toBe('Home Assistant');
    expect(ha.src).toBe(dataUrl(ha.svg));
  });
});
