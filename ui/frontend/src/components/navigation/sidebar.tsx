import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { LogOut, User, ChevronDown } from 'lucide-react';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useAuth } from '@/providers';
import { useNavItems, NavLink, NavSectionCollapsible } from './index';
import { VersionFooter } from './version-footer';
import { ThemeToggle } from '@/components/theme/theme-toggle';

export function Sidebar() {
  const { t } = useTranslation('shell');
  const { user, logout } = useAuth();
  const { mainItems, adminSection, navHrefs } = useNavItems();
  return (
    // The rail is night in both themes: `dark` gives everything inside it
    // (ghost buttons, muted text, the focus ring) its night tokens.
    <aside className="dark hidden md:flex md:fixed md:left-0 md:top-0 w-64 flex-col h-screen border-r border-sidebar-border bg-sidebar text-sidebar-foreground [--ring:var(--sidebar-ring)]">
      {/* Logo: a brand mark, not a heading (each page has its own h1) */}
      <div className="px-4 py-4">
        <Link to="/games" className="flex items-center gap-2.5 rounded-md">
          <img src="/logo.svg" alt="" className="h-8 w-8" />
          <span className="text-base font-semibold leading-[22px]">{t('appName')}</span>
        </Link>
      </div>

      {/* Navigation */}
      <nav className="flex-1 overflow-y-auto px-3 pb-4">
        {/* Main navigation items */}
        <ul className="space-y-0.5">
          {mainItems.map((item) => (
            <li key={item.href}>
              <NavLink {...item} navHrefs={navHrefs} />
            </li>
          ))}
        </ul>

        {/* Admin section (admin only) */}
        {user?.isAdmin && (
          <div className="mt-6">
            <NavSectionCollapsible {...adminSection} navHrefs={navHrefs} />
          </div>
        )}
      </nav>

      {/* User menu at bottom */}
      <div className="flex items-center gap-2 border-t border-sidebar-border p-3">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" className="flex-1 justify-between">
              <span className="flex items-center gap-2">
                <User className="h-4 w-4" />
                <span className="truncate">{user?.username}</span>
              </span>
              <ChevronDown className="h-4 w-4 opacity-50" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-56">
            <DropdownMenuItem asChild className="cursor-pointer">
              <Link to="/profile">
                <User className="mr-2 h-4 w-4" />
                <span>{t('account.profile')}</span>
              </Link>
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => void logout()} className="cursor-pointer">
              <LogOut className="mr-2 h-4 w-4" />
              <span>{t('account.signOut')}</span>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <ThemeToggle />
      </div>

      {/* Version */}
      <VersionFooter />
    </aside>
  );
}
