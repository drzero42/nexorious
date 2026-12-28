import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Menu, Search } from 'lucide-react';
import { Avatar, AvatarFallback } from '@/components/ui/avatar';
import { useAuth } from '@/providers';
import { Button } from '@/components/ui/button';
import { useOpenCommandMenu } from '@/components/command-menu';
import { ThemeToggle } from '@/components/theme/theme-toggle';
import { NavDrawer } from './nav-drawer';

export function MobileNav() {
  const { t } = useTranslation('shell');
  const { user } = useAuth();
  const openCommandMenu = useOpenCommandMenu();

  return (
    <div className="dark flex md:hidden items-center justify-between border-b border-sidebar-border bg-sidebar pt-[calc(0.5rem+env(safe-area-inset-top))] pr-[calc(0.75rem+env(safe-area-inset-right))] pb-2 pl-[calc(0.75rem+env(safe-area-inset-left))] text-sidebar-foreground [--accent:var(--sidebar-accent)]! [--ring:var(--sidebar-ring)]!">
      {/* Hamburger and Logo */}
      <div className="flex items-center gap-3">
        <NavDrawer icon={Menu} />

        <Link
          to="/games"
          // Not current on the pages under /games: a wishlisted game is not in the Library.
          activeOptions={{ exact: true, includeSearch: false }}
          className="flex items-center gap-2 rounded-md text-base font-semibold"
        >
          <img src="/logo.svg" alt="" className="h-7 w-7" />
          {t('appName')}
        </Link>
      </div>

      {/* Right-hand controls */}
      <div className="flex items-center gap-1">
        <Button
          variant="ghost"
          size="icon"
          onClick={openCommandMenu}
          aria-label={t('commandMenu.openMobile')}
        >
          <Search className="h-5 w-5" />
        </Button>
        <ThemeToggle />
        <Link to="/profile">
          <Avatar className="h-8 w-8">
            <AvatarFallback>{user?.username?.charAt(0).toUpperCase()}</AvatarFallback>
          </Avatar>
        </Link>
      </div>
    </div>
  );
}
