import { Check, KeyRound, LogOut, Monitor, Moon, Plug, Shield, Sun, Trash, Upload, User, X, type IconNode } from 'lucide';

/** Our icon names → lucide icons. Named imports keep the bundle to these icons. */
export const ICONS = {
  user: User,
  shield: Shield,
  app: Plug,
  logout: LogOut,
  upload: Upload,
  delete: Trash,
  check: Check,
  x: X,
  sun: Sun,
  moon: Moon,
  monitor: Monitor,
  key: KeyRound,
} as const satisfies Record<string, IconNode>;

export type IconName = keyof typeof ICONS;
