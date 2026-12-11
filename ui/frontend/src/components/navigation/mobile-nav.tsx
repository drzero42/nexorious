import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { Menu, LogOut } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { Avatar, AvatarFallback } from '@/components/ui/avatar';
import { useAuth } from '@/providers';
import { useNavItems, NavLink, NavSectionCollapsible } from './index';
import { ThemeToggle } from '@/components/theme/theme-toggle';

export function MobileNav() {
  const { t } = useTranslation('shell');
  const [open, setOpen] = useState(false);
  const { user, logout } = useAuth();
  const { mainItems, adminSection, navHrefs } = useNavItems();

  const handleNavigate = () => {
    setOpen(false);
  };

  const handleLogout = () => {
    setOpen(false);
    void logout();
  };

  return (
    <div className="dark flex md:hidden items-center justify-between border-b border-sidebar-border bg-sidebar px-3 py-2 text-sidebar-foreground [--accent:var(--sidebar-accent)]! [--ring:var(--sidebar-ring)]!">
      {/* Hamburger and Logo */}
      <div className="flex items-center gap-3">
        <Sheet open={open} onOpenChange={setOpen}>
          <SheetTrigger asChild>
            <Button variant="ghost" size="icon">
              <Menu className="h-5 w-5" />
              <span className="sr-only">{t('mobileNav.toggleMenu')}</span>
            </Button>
          </SheetTrigger>
          <SheetContent
            side="left"
            className="dark flex w-72 flex-col gap-0 border-sidebar-border bg-sidebar p-0 text-sidebar-foreground [--accent:var(--sidebar-accent)]! [--ring:var(--sidebar-ring)]!"
          >
            <SheetHeader className="p-4">
              <SheetTitle>
                <Link to="/games" onClick={handleNavigate} className="flex items-center gap-2">
                  <img src="/logo.svg" alt="" className="h-7 w-7" />
                  {t('appName')}
                </Link>
              </SheetTitle>
            </SheetHeader>

            <nav className="min-h-0 flex-1 overflow-y-auto px-3 pb-4">
              {/* Main navigation items */}
              <ul className="space-y-1">
                {mainItems.map((item) => (
                  <li key={item.href}>
                    <NavLink {...item} navHrefs={navHrefs} onNavigate={handleNavigate} />
                  </li>
                ))}
              </ul>

              {/* Admin section (admin only) */}
              {user?.isAdmin && (
                <div className="mt-6">
                  <NavSectionCollapsible
                    {...adminSection}
                    navHrefs={navHrefs}
                    onNavigate={handleNavigate}
                  />
                </div>
              )}

              {/* Account section */}
              <div className="mt-6 border-t border-sidebar-border pt-4">
                <p className="mb-2 px-3 text-sm font-medium text-sidebar-muted-foreground">
                  {t('account.heading')}
                </p>
                <ul className="space-y-1">
                  <li>
                    <Link
                      to="/profile"
                      onClick={handleNavigate}
                      className="flex h-9 items-center gap-2 rounded-md px-3 text-sm transition-colors hover:bg-sidebar-accent/70"
                    >
                      <Avatar className="h-6 w-6">
                        <AvatarFallback className="text-xs">
                          {user?.username?.charAt(0).toUpperCase()}
                        </AvatarFallback>
                      </Avatar>
                      <span>{user?.username}</span>
                    </Link>
                  </li>
                  <li>
                    <button
                      onClick={handleLogout}
                      className="flex h-9 w-full items-center gap-2 rounded-md px-3 text-left text-sm transition-colors hover:bg-sidebar-accent/70"
                    >
                      <LogOut className="h-4 w-4" />
                      <span>{t('account.signOut')}</span>
                    </button>
                  </li>
                </ul>
              </div>
            </nav>
          </SheetContent>
        </Sheet>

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
