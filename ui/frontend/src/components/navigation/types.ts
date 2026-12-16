import type { ReactNode } from 'react';

export interface NavItem {
  href: string;
  label: string;
  icon: ReactNode;
  badge?: number;
  badgeHref?: string; // Where clicking the badge navigates
  /** A page outside the SPA (the help, lib/help-links.ts): a plain link opened in a new tab. */
  fullPage?: boolean;
}

export interface NavSection {
  label: string;
  icon: ReactNode;
  items: NavItem[];
  defaultOpen?: boolean;
  needsAttention?: boolean; // Add this - when true, section auto-expands
}
