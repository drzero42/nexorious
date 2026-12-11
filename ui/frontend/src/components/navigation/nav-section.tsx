import { useState } from 'react';
import { ChevronDown } from 'lucide-react';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible';
import { cn } from '@/lib/utils';
import { NavLink } from './nav-link';
import type { NavSection } from './types';

interface NavSectionCollapsibleProps extends NavSection {
  /** Every href in the navigation; see NavLink. */
  navHrefs: readonly string[];
  onNavigate?: () => void;
  /** See NavLink: an icon rail between md and lg. */
  rail?: boolean;
}

export function NavSectionCollapsible({
  label,
  icon,
  items,
  defaultOpen = false,
  needsAttention = false,
  navHrefs,
  onNavigate,
  rail = false,
}: NavSectionCollapsibleProps) {
  // Track if the user has manually closed the section
  const [userClosed, setUserClosed] = useState(false);

  // Open if: needsAttention is true (and user hasn't closed), OR defaultOpen, OR user opened
  // The key insight: needsAttention=true should force open unless user explicitly closed
  const isOpen = needsAttention ? !userClosed : defaultOpen;
  const [manualOpen, setManualOpen] = useState<boolean | null>(null);

  // Final open state: manual override takes precedence, then computed state
  const finalIsOpen = manualOpen !== null ? manualOpen : isOpen;

  const handleOpenChange = (open: boolean) => {
    setManualOpen(open);
    if (!open && needsAttention) {
      setUserClosed(true);
    }
  };

  return (
    <Collapsible open={finalIsOpen} onOpenChange={handleOpenChange}>
      <CollapsibleTrigger
        className={cn(
          'flex h-9 w-full items-center justify-between rounded-md px-3 transition-colors hover:bg-sidebar-accent/70',
          rail && 'md:max-lg:justify-center md:max-lg:gap-0.5 md:max-lg:px-0',
        )}
      >
        <span className="flex items-center gap-2.5 text-sm font-medium text-sidebar-muted-foreground">
          {icon}
          <span className={cn(rail && 'md:max-lg:sr-only')}>{label}</span>
        </span>
        <ChevronDown
          className={cn(
            'h-4 w-4 text-sidebar-muted-foreground transition-transform',
            isOpen && 'rotate-180',
          )}
        />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ul
          className={cn(
            'mt-1 ml-4 space-y-0.5 border-l border-sidebar-border pl-2',
            rail &&
              'md:max-lg:ml-0 md:max-lg:border-l-0 md:max-lg:border-t md:max-lg:pl-0 md:max-lg:pt-1',
          )}
        >
          {items.map((item) => (
            <li key={item.href}>
              <NavLink {...item} navHrefs={navHrefs} onNavigate={onNavigate} rail={rail} />
            </li>
          ))}
        </ul>
      </CollapsibleContent>
    </Collapsible>
  );
}
