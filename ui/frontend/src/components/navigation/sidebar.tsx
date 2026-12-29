import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { LogOut, User, ChevronDown, ExternalLink, PanelLeftOpen, Search } from 'lucide-react';
import { Button } from '@/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useAuth } from '@/providers';
import { useNavItems, NavLink, NavSectionCollapsible } from './index';
import { useActiveNavHref } from './use-active-nav-href';
import { useSupportLinks } from './use-support-links';
import { VersionFooter } from './version-footer';
import { NavDrawer } from './nav-drawer';
import { ThemeToggle } from '@/components/theme/theme-toggle';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { commandMenuKeys, useOpenCommandMenu } from '@/components/command-menu';

export function Sidebar() {
  const { t } = useTranslation('shell');
  const { user, logout } = useAuth();
  const { mainItems, adminSection, navHrefs } = useNavItems();
  const activeHref = useActiveNavHref(navHrefs);
  const supportLinks = useSupportLinks();
  const openCommandMenu = useOpenCommandMenu();
  return (
    // The rail is violet in daylight and night in the night theme (its
    // tokens, globals.css). `dark` gives everything inside it light text;
    // --accent and --ring follow the rail so ghost buttons and focus match it.
    // From md to lg it is a 72px icon rail; from lg the full 256px rail.
    <aside className="dark hidden md:flex md:fixed md:left-0 md:top-0 md:w-[calc(72px+env(safe-area-inset-left))] lg:w-[calc(16rem+env(safe-area-inset-left))] flex-col h-dvh pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)] pl-[env(safe-area-inset-left)] border-r border-sidebar-border bg-sidebar text-sidebar-foreground [--accent:var(--sidebar-accent)]! [--ring:var(--sidebar-ring)]!">
      {/* Logo: a brand mark, not a heading (each page has its own h1) */}
      <div className="px-4 py-4 md:max-lg:px-0 md:max-lg:flex md:max-lg:justify-center">
        <Link
          to="/games"
          // Not current on the pages under /games: a wishlisted game is not in the Library.
          activeOptions={{ exact: true, includeSearch: false }}
          className="flex items-center gap-2.5 rounded-md"
        >
          <img src="/logo.svg" alt="" className="h-8 w-8" />
          <span className="text-base font-semibold leading-[22px] md:max-lg:sr-only">
            {t('appName')}
          </span>
        </Link>
      </div>

      {/* Rail only: expand into the full navigation, with the labels and the
          version footer the rail has no room for */}
      <div className="hidden pb-2 md:max-lg:flex md:max-lg:justify-center">
        <NavDrawer icon={PanelLeftOpen} />
      </div>

      <TooltipProvider delayDuration={200}>
        {/* The Command menu; the rail has room for its icon only */}
        <div className="px-3 pb-3 md:max-lg:flex md:max-lg:justify-center md:max-lg:px-0">
          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                onClick={openCommandMenu}
                aria-keyshortcuts={commandMenuKeys.aria}
                className="flex h-9 w-full items-center gap-2.5 rounded-md bg-sidebar-accent/50 px-3 text-sm text-sidebar-muted-foreground transition-colors hover:bg-sidebar-accent md:max-lg:w-9 md:max-lg:justify-center md:max-lg:px-0"
              >
                <Search className="h-4 w-4 shrink-0" />
                <span className="truncate md:max-lg:sr-only">{t('commandMenu.open')}</span>
                <kbd aria-hidden="true" className="ml-auto shrink-0 text-xs md:max-lg:hidden">
                  {commandMenuKeys.label}
                </kbd>
              </button>
            </TooltipTrigger>
            <TooltipContent side="right" className="hidden md:max-lg:block" aria-hidden="true">
              {t('commandMenu.open')} {commandMenuKeys.label}
            </TooltipContent>
          </Tooltip>
        </div>

        {/* Navigation */}
        <nav className="flex-1 overflow-y-auto px-3 pb-4 md:max-lg:px-2">
          {/* Main navigation items */}
          <ul className="space-y-0.5">
            {mainItems.map((item) => (
              <li key={item.href}>
                <NavLink {...item} activeHref={activeHref} rail />
              </li>
            ))}
          </ul>

          {/* Admin section (admin only) */}
          {user?.isAdmin && (
            <div className="mt-6">
              <NavSectionCollapsible {...adminSection} activeHref={activeHref} rail />
            </div>
          )}
        </nav>
      </TooltipProvider>

      {/* User menu at bottom */}
      <div className="flex items-center gap-2 border-t border-sidebar-border p-3 md:max-lg:flex-col md:max-lg:px-2">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              className="flex-1 justify-between md:max-lg:w-9 md:max-lg:flex-none md:max-lg:justify-center md:max-lg:px-0"
            >
              <span className="flex items-center gap-2">
                <User className="h-4 w-4" />
                <span className="truncate md:max-lg:sr-only">{user?.username}</span>
              </span>
              <ChevronDown className="h-4 w-4 opacity-50 md:max-lg:hidden" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-56">
            <DropdownMenuItem asChild className="cursor-pointer">
              <Link to="/profile">
                <User className="mr-2 h-4 w-4" />
                <span>{t('account.profile')}</span>
              </Link>
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            {supportLinks.map(({ label, icon: Icon, external, anchor }) => (
              <DropdownMenuItem key={anchor.href} asChild className="cursor-pointer">
                <a {...anchor}>
                  <Icon className="mr-2 h-4 w-4" />
                  <span>{label}</span>
                  {external && <ExternalLink className="ml-auto size-3! opacity-50" />}
                </a>
              </DropdownMenuItem>
            ))}
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => void logout()} className="cursor-pointer">
              <LogOut className="mr-2 h-4 w-4" />
              <span>{t('account.signOut')}</span>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <ThemeToggle />
      </div>

      {/* Version */}
      <div className="md:max-lg:hidden">
        <VersionFooter />
      </div>
    </aside>
  );
}
