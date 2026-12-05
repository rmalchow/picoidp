#!/usr/bin/env node
// Generates the built-in application logos (openspec change client-logos, design Decisions 2-4):
//   backend/internal/applogos/{name}.svg            one per name below, the Simple Icons mark on a white disc
//   frontend/projects/admin/src/app/app-logos.ts    the names and titles for the admin app's picker
//
// Usage: node frontend/scripts/app-logos.mjs   (from anywhere; needs npm and network access)
//
// The pinned simple-icons release is fetched with `npm pack` (npm checks the registry's integrity
// hash) into a temporary directory that is removed afterwards. Only marks the release offers under
// CC0 are taken; any other licence fails the run, naming the mark.

import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const VERSION = '16.39.0';
const MIN_CONTRAST = 1.5; // below this against white, the mark is drawn black (Decision 4)

// Simple Icons slugs. A name is the slug; `upload` is reserved for uploaded logos.
const NAMES = [
  'actualbudget', 'adguard', 'ansible', 'argo', 'audiobookshelf', 'authentik', 'bitwarden', 'bookstack',
  'calibreweb', 'codeberg', 'confluence', 'discourse', 'element', 'emby', 'freshrss', 'frigate', 'ghost',
  'gitea', 'gitlab', 'grafana', 'homarr', 'homeassistant', 'immich', 'influxdb', 'jellyfin', 'jira',
  'jitsi', 'jupyter', 'karakeep', 'kibana', 'kubernetes', 'longhorn', 'mastodon', 'matrix', 'mattermost',
  'mealie', 'minio', 'n8n', 'nextcloud', 'nginxproxymanager', 'nodered', 'ntfy', 'openmediavault', 'opnsense',
  'openproject', 'opensearch', 'openvpn', 'outline', 'owncloud', 'paperlessngx', 'pfsense', 'pihole', 'pixelfed',
  'plex', 'portainer', 'prometheus', 'proxmox', 'qbittorrent', 'radarr', 'rancher', 'rocketdotchat', 'roundcube',
  'searxng', 'sonarqubeserver', 'sonarr', 'sonatype', 'syncthing', 'synology', 'tailscale',
  'traefikproxy', 'transmission', 'truenas', 'uptimekuma', 'vault', 'vaultwarden', 'vikunja', 'wallabag',
  'wikidotjs', 'wireguard', 'wordpress', 'zulip',
];

// Titles that differ from Simple Icons' own.
const TITLES = {
  argo: 'Argo CD',
  qbittorrent: 'qBittorrent',
  radarr: 'Radarr',
  sonarqubeserver: 'SonarQube',
  sonarr: 'Sonarr',
  sonatype: 'Sonatype Nexus',
};

// Marks that fill their whole 24×24 box reach the disc's edge; they are drawn smaller, about the centre.
const SCALE = {
  opnsense: 0.8,
  pfsense: 0.8,
  roundcube: 0.8,
};

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const svgDir = join(root, 'backend/internal/applogos');
const tsFile = join(root, 'frontend/projects/admin/src/app/app-logos.ts');

// Throws rather than exiting, so that the finally below removes the temporary directory; nothing
// has been written when it is called.
function fail(msg) {
  throw new Error(`app-logos: ${msg}`);
}

function luminance(hex) {
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

const contrastOnWhite = (hex) => 1.05 / (luminance(hex) + 0.05);

const quote = (s) => `'${s.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`;

const escapeXml = (s) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

if (NAMES.includes('upload')) fail('"upload" is reserved and cannot be a name');

const tmp = mkdtempSync(join(tmpdir(), 'app-logos-'));
try {
  const tgz = execFileSync('npm', ['pack', `simple-icons@${VERSION}`, '--silent'], { cwd: tmp })
    .toString()
    .trim()
    .split('\n')
    .pop();
  execFileSync('tar', ['xzf', tgz], { cwd: tmp });
  const pkg = join(tmp, 'package');
  const data = JSON.parse(readFileSync(join(pkg, 'data/simple-icons.json'), 'utf8'));
  const icons = Array.isArray(data) ? data : data.icons;

  const out = [];
  for (const name of NAMES) {
    const entry = icons.find((e) => e.slug === name);
    if (!entry) fail(`${name}: not in simple-icons ${VERSION}`);
    const licence = entry.license?.type;
    if (licence && licence !== 'CC0-1.0') fail(`${name}: licensed ${licence}, not CC0-1.0`);
    const source = readFileSync(join(pkg, 'icons', `${name}.svg`), 'utf8');
    const path = source.match(/<path d="([^"]+)"/)?.[1];
    if (!path) fail(`${name}: no path in the icon file`);
    const hex = entry.hex.toLowerCase();
    const fill = contrastOnWhite(hex) < MIN_CONTRAST ? '#000000' : `#${hex}`;
    const title = TITLES[name] ?? entry.title;
    out.push({ name, title, fill, path, scale: SCALE[name] });
  }

  for (const f of readdirSync(svgDir)) if (f.endsWith('.svg')) rmSync(join(svgDir, f));
  for (const { name, title, fill, path, scale } of out) {
    const transform = scale ? ` transform="translate(12 12) scale(${scale}) translate(-12 -12)"` : '';
    writeFileSync(
      join(svgDir, `${name}.svg`),
      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><title>${escapeXml(title)}</title>` +
        `<circle cx="12" cy="12" r="19" fill="#fff"/><path${transform} fill="${fill}" d="${path}"/></svg>\n`,
    );
  }

  const sorted = [...out].sort((a, b) => a.title.localeCompare(b.title, 'en', { sensitivity: 'base' }));
  writeFileSync(
    tsFile,
    `// Generated by frontend/scripts/app-logos.mjs from simple-icons ${VERSION}. Do not edit.\n` +
      `export const APP_LOGOS: readonly { name: string; title: string }[] = [\n` +
      sorted.map((l) => `  { name: ${quote(l.name)}, title: ${quote(l.title)} },\n`).join('') +
      `];\n`,
  );
  console.log(`app-logos: ${out.length} logos written`);
} catch (err) {
  console.error(err.message);
  process.exitCode = 1;
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
