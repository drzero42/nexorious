import type { ReactNode } from 'react';
import { Link, type LinkProps } from '@tanstack/react-router';
import { Button } from '@/components/ui/button';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { cn } from '@/lib/utils';

interface PageHeaderProps {
  /** The page's one h1. */
  title: ReactNode;
  /** Shown beside the title on its baseline, e.g. "7 games". */
  count?: ReactNode;
  description?: ReactNode;
  /** A back link (or button) shown above the title. */
  back?: ReactNode;
  /** Right-aligned actions; use PageHeaderLinkAction for icon-only on mobile. */
  actions?: ReactNode;
  className?: string;
}

/** The header every page starts with: back link, h1, count, description, actions. */
export function PageHeader({
  title,
  count,
  description,
  back,
  actions,
  className,
}: PageHeaderProps) {
  return (
    <header className={cn('mb-4 space-y-2', className)}>
      {back && <div className="-ml-1">{back}</div>}
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1">
          <h1 className="min-w-0 break-words text-heading-xl">{title}</h1>
          {count != null && (
            <span className="text-sm whitespace-nowrap text-muted-foreground tabular-nums">
              {count}
            </span>
          )}
        </div>
        {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
      </div>
      {description && <div className="text-sm text-muted-foreground">{description}</div>}
    </header>
  );
}

interface PageHeaderLinkActionProps {
  to: LinkProps['to'];
  icon: ReactNode;
  /** The visible label from `sm`, and the accessible name and tooltip below it. */
  label: string;
  variant?: 'default' | 'outline';
}

/** A header action that becomes an icon-only button below `sm`. */
export function PageHeaderLinkAction({
  to,
  icon,
  label,
  variant = 'default',
}: PageHeaderLinkActionProps) {
  return (
    <TooltipProvider delayDuration={200}>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button asChild variant={variant} className="max-sm:w-9 max-sm:px-0">
            <Link to={to}>
              {icon}
              <span className="max-sm:sr-only">{label}</span>
            </Link>
          </Button>
        </TooltipTrigger>
        <TooltipContent className="sm:hidden" aria-hidden="true">
          {label}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
