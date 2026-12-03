import {
  Check, ChevronDown, ChevronRight, Copy, Download, Fingerprint, Folder, FolderInput, FolderOpen, KeyRound, Lock, LogOut,
  Monitor, Moon, Pencil, Plug, Plus, RefreshCw, ScrollText, Search, Shield, Sun, Trash, Upload, User, Users, X,
  type IconNode,
} from 'lucide';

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
  edit: Pencil,
  copy: Copy,
  download: Download,
  passkey: Fingerprint,
  folder: Folder,
  'folder-open': FolderOpen,
  users: Users,
  search: Search,
  plus: Plus,
  move: FolderInput,
  'chevron-right': ChevronRight,
  'chevron-down': ChevronDown,
  history: ScrollText,
  lock: Lock,
  refresh: RefreshCw,
} as const satisfies Record<string, IconNode>;

export type IconName = keyof typeof ICONS;
