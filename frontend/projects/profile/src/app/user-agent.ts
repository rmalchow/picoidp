import { t } from './i18n';

// "Firefox 161 on Linux" from a user-agent string. Order matters: Edge's string also says Chrome,
// Chrome's also says Safari; Android's also says Linux, iOS's also says Mac OS X.
const BROWSERS: [RegExp, string][] = [
  [/Edg(?:e|A|iOS)?\/(\d+)/, 'Edge'],
  [/OPR\/(\d+)/, 'Opera'],
  [/Firefox\/(\d+)/, 'Firefox'],
  [/Chrome\/(\d+)/, 'Chrome'],
  [/Version\/(\d+)[\d.]*.*Safari\//, 'Safari'],
];
const SYSTEMS: [RegExp, string][] = [
  [/Windows/, 'Windows'],
  [/Android/, 'Android'],
  [/iPhone/, 'iPhone'],
  [/iPad/, 'iPad'],
  [/Mac OS X/, 'macOS'],
  [/CrOS/, 'ChromeOS'],
  [/Linux/, 'Linux'],
];

/** The browser and system of a user agent in words; the raw string when no browser is recognised. */
export function describeUserAgent(ua: string): string {
  const browser = BROWSERS.map(([re, name]) => [ua.match(re), name] as const).find(([m]) => m);
  if (!browser) return ua || t('profile.ua.unknown');
  const [m, name] = browser;
  const system = SYSTEMS.find(([re]) => re.test(ua));
  return system ? t('profile.ua.on', { browser: `${name} ${m![1]}`, system: system[1] }) : `${name} ${m![1]}`;
}
