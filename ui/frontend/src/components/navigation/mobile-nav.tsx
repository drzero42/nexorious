import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Menu } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Avatar, AvatarFallback } from '@/components/ui/avatar';
import { useAuth } from '@/providers';
import { ThemeToggle } from '@/components/theme/theme-toggle';
import { NavDrawer, NavDrawerDot } from './nav-drawer';

export function MobileNav() {
  const { t } = useTranslation('shell');
  const { user } = useAuth();

  return (
    <div className="dark flex md:hidden items-center justify-between border-b border-sidebar-border bg-sidebar px-3 py-2 text-sidebar-foreground [--accent:var(--sidebar-accent)]! [--ring:var(--sidebar-ring)]!">
      {/* Hamburger and Logo */}
      <div className="flex items-center gap-3">
        <NavDrawer>
          <Button variant="ghost" size="icon" className="relative">
            <Menu className="h-5 w-5" />
            <span className="sr-only">{t('mobileNav.toggleMenu')}</span>
            <NavDrawerDot />
          </Button>
        </NavDrawer>

        <Link to="/games" className="flex items-center gap-2 rounded-md text-base font-semibold">
          <img src="/logo.svg" alt="" className="h-7 w-7" />
          {t('appName')}
        </Link>
      </div>

      {/* Right-hand controls */}
      <div className="flex items-center gap-1">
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
