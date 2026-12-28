import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { ExternalLink, LogOut, type LucideIcon } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet';
import { Avatar, AvatarFallback } from '@/components/ui/avatar';
import { useAuth } from '@/providers';
import { useNavItems } from './nav-items';
import { NavLink } from './nav-link';
import { NavSectionCollapsible } from './nav-section';
import { VersionFooter } from './version-footer';
import { useActiveNavHref } from './use-active-nav-href';
import { useSupportLinks } from './use-support-links';
import { useFooterNews } from './use-footer-news';

interface NavDrawerProps {
  /** The icon of the button that opens the drawer. */
  icon: LucideIcon;
}

/**
 * The full navigation in a drawer that slides in from the left: the nav
 * items, the account and support links, and the version footer. Phones open it from the
 * top bar, and the icon rail (md to lg) opens it to show what the rail has no
 * room for: the labels and the footer.
 */
export function NavDrawer({ icon: Icon }: NavDrawerProps) {
  const { t } = useTranslation('shell');
  const [open, setOpen] = useState(false);
  const { user, logout } = useAuth();
  const { mainItems, adminSection, navHrefs } = useNavItems();
  const activeHref = useActiveNavHref(navHrefs);
  const supportLinks = useSupportLinks();

  const handleNavigate = () => {
    setOpen(false);
  };

  const handleLogout = () => {
    setOpen(false);
    void logout();
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" className="relative">
          <Icon className="h-5 w-5" />
          <span className="sr-only">{t('navDrawer.open')}</span> <NewsDot />
        </Button>
      </SheetTrigger>
      <SheetContent
        side="left"
        className="dark flex w-72 flex-col gap-0 border-sidebar-border bg-sidebar p-0 text-sidebar-foreground [--accent:var(--sidebar-accent)]! [--ring:var(--sidebar-ring)]!"
      >
        <SheetHeader className="p-4">
          <SheetTitle>
            <Link
              to="/games"
              // Not current on the pages under /games: a wishlisted game is not in the Library.
              activeOptions={{ exact: true, includeSearch: false }}
              onClick={handleNavigate}
              className="flex items-center gap-2"
            >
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
                <NavLink {...item} activeHref={activeHref} onNavigate={handleNavigate} />
              </li>
            ))}
          </ul>

          {/* Admin section (admin only) */}
          {user?.isAdmin && (
            <div className="mt-6">
              <NavSectionCollapsible
                {...adminSection}
                activeHref={activeHref}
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
              {supportLinks.map(({ label, icon: SupportIcon, external, anchor }) => (
                <li key={anchor.href}>
                  <a
                    {...anchor}
                    onClick={handleNavigate}
                    className="flex h-9 items-center gap-2 rounded-md px-3 text-sm transition-colors hover:bg-sidebar-accent/70"
                  >
                    <SupportIcon className="h-4 w-4" />
                    <span>{label}</span>
                    {external && <ExternalLink className="ml-auto h-3 w-3 opacity-50" />}
                  </a>
                </li>
              ))}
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

        {/* Version: pinned below the scrolling nav, as in the sidebar */}
        <div className="border-t border-sidebar-border pt-3">
          <VersionFooter />
        </div>
      </SheetContent>
    </Sheet>
  );
}

/**
 * A dot on the drawer's button while the footer inside has news: a newer
 * version or changelog entries the user has not seen. Without it, nothing
 * outside the closed drawer would say so.
 */
function NewsDot() {
  const { t } = useTranslation('shell');
  const { unseenChanges, updateUrl } = useFooterNews();

  const label = updateUrl
    ? t('versionFooter.updateAvailable')
    : unseenChanges
      ? t('whatsNew.unseen')
      : null;
  if (!label) return null;

  return (
    <span className="absolute top-1.5 right-1.5 h-2 w-2 rounded-full bg-primary">
      <span className="sr-only">{label}</span>
    </span>
  );
}
