import { Link, useNavigate, useRouterState } from '@tanstack/react-router';
import { cn } from '@/lib/utils';
import { helpLinkProps } from '@/lib/help-links';
import { NavBadge } from '@/components/ui/nav-badge';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';
import type { NavItem } from './types';

interface NavLinkProps extends NavItem {
  /**
   * The href of every item in the navigation this link belongs to (the main
   * items and the admin section). Only the longest href that matches the
   * current path is active, so exactly one item is highlighted.
   */
  navHrefs: readonly string[];
  onNavigate?: () => void;
  /**
   * In the desktop sidebar: between md and lg it is a 72px icon rail, where the
   * label is hidden (still the link's name) and shown as a tooltip.
   */
  rail?: boolean;
  className?: string;
}

// `/admin` matches only itself: its children are items of their own.
function matchesPath(href: string, pathname: string): boolean {
  if (pathname === href) return true;
  if (href === '/admin' || href === '/') return false;
  return pathname.startsWith(href.endsWith('/') ? href : `${href}/`);
}

/** The href of the navigation item to mark active on `pathname`, if any. */
function activeNavHref(pathname: string, navHrefs: readonly string[]): string | undefined {
  let best: string | undefined;
  for (const href of navHrefs) {
    if (matchesPath(href, pathname) && (best === undefined || href.length > best.length)) {
      best = href;
    }
  }
  return best;
}

export function NavLink({
  href,
  label,
  icon,
  badge,
  badgeHref,
  fullPage = false,
  navHrefs,
  onNavigate,
  rail = false,
  className,
}: NavLinkProps) {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const navigate = useNavigate();

  const isActive = activeNavHref(pathname, navHrefs) === href;

  const handleBadgeClick = (e: React.MouseEvent) => {
    if (badgeHref) {
      e.preventDefault();
      e.stopPropagation();
      navigate({ to: badgeHref });
      onNavigate?.();
    }
  };

  const handleClick = () => {
    onNavigate?.();
  };

  const linkClassName = cn(
    'relative flex h-9 items-center justify-between gap-2 rounded-md px-3 text-sm text-sidebar-foreground transition-colors',
    isActive ? 'bg-sidebar-accent font-medium' : 'hover:bg-sidebar-accent/70',
    rail && 'md:max-lg:justify-center md:max-lg:px-0',
    className,
  );

  const content = (
    <>
      <span className="flex items-center gap-2.5">
        {icon}
        <span className={cn(rail && 'md:max-lg:sr-only')}>{label}</span>
      </span>
      <span
        className={cn(
          'flex items-center gap-2',
          rail && 'md:max-lg:absolute md:max-lg:top-0.5 md:max-lg:right-1',
        )}
      >
        {badge !== undefined && badge > 0 && (
          <NavBadge
            count={badge}
            onClick={badgeHref ? handleBadgeClick : undefined}
            className={cn(rail && 'md:max-lg:h-4 md:max-lg:min-w-4 md:max-lg:px-1')}
          />
        )}
        {isActive && (
          <span
            aria-hidden="true"
            className={cn(
              'h-1.5 w-1.5 rounded-full bg-sidebar-primary',
              rail && 'md:max-lg:hidden',
            )}
          />
        )}
      </span>
    </>
  );

  const link = fullPage ? (
    <a href={href} {...helpLinkProps} onClick={handleClick} className={linkClassName}>
      {content}
    </a>
  ) : (
    <Link
      to={href}
      onClick={handleClick}
      // Exactly one item is current: ours, not the router's fuzzy match (the
      // router only adds aria-current on an exact match, which is ours too).
      activeOptions={{ exact: true, includeSearch: false }}
      aria-current={isActive ? 'page' : undefined}
      data-active={isActive || undefined}
      className={linkClassName}
    >
      {content}
    </Link>
  );

  if (!rail) return link;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{link}</TooltipTrigger>
      <TooltipContent side="right" className="hidden md:max-lg:block" aria-hidden="true">
        {label}
      </TooltipContent>
    </Tooltip>
  );
}
