import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Clock, Gamepad2, Monitor } from 'lucide-react';
import { ChoosePlatformsButton } from '@/components/choose-platforms-button';
import { PlatformDetailFields } from '@/components/games/platform-detail-fields';
import { PlatformSelectorCompact, type PlatformSelection } from '@/components/ui/platform-selector';
import { splitByIgdb } from '@/lib/igdb-platforms';
import { DEFAULT_COPY_DETAIL, type CopyDetails } from '@/lib/new-copies';
import { offeredPlatforms } from '@/lib/offered-platforms';
import type { Platform } from '@/types/platform';

// Disclosure arrows: decorative glyphs, not text.
const EXPANDED = '\u25BC';
const COLLAPSED = '\u25B6';

function DisclosureArrow({ open }: { open: boolean }) {
  return (
    <span className="ml-auto text-xs text-muted-foreground" aria-hidden="true">
      {open ? EXPANDED : COLLAPSED}
    </span>
  );
}

interface PlatformCheckboxesProps {
  /** All of them; it offers those that are on for the user. */
  platforms: Platform[];
  /** The platforms IGDB lists for the game; the others are folded away. */
  igdbPlatformIds?: number[];
  selectedPlatforms: PlatformSelection[];
  onChange: (selections: PlatformSelection[]) => void;
  disabled?: boolean;
}

/**
 * The platforms to tick for a game's new Copies, those IGDB lists for it
 * first; all of them in one list when IGDB lists none.
 */
export function PlatformCheckboxes({
  platforms,
  igdbPlatformIds,
  selectedPlatforms,
  onChange,
  disabled = false,
}: PlatformCheckboxesProps) {
  const { t } = useTranslation(['games', 'shell']);
  const [showOthers, setShowOthers] = useState(false);
  const { listed, others } = useMemo(
    () =>
      splitByIgdb(
        offeredPlatforms(
          platforms,
          selectedPlatforms.map((s) => s.platform),
        ),
        igdbPlatformIds,
      ),
    [platforms, selectedPlatforms, igdbPlatformIds],
  );
  const shared = { selectedPlatforms, onChange, disabled };

  if (listed.length === 0)
    return (
      <div className="space-y-3">
        <PlatformSelectorCompact availablePlatforms={others} {...shared} />
        <ChoosePlatformsButton />
      </div>
    );

  return (
    <div className="space-y-6">
      <div className="space-y-3">
        <div className="flex items-center gap-2 text-sm font-medium">
          <Gamepad2 className="h-4 w-4" />
          <span>{t('platformSelector.availableOn', { ns: 'shell' })}</span>
        </div>
        <PlatformSelectorCompact availablePlatforms={listed} {...shared} />
      </div>

      {others.length > 0 && (
        <div className="space-y-3 pt-2 border-t">
          <button
            type="button"
            onClick={() => setShowOthers(!showOthers)}
            aria-expanded={showOthers}
            className="flex min-h-6 items-center gap-2 text-sm font-medium text-muted-foreground hover:text-foreground transition-colors w-full"
          >
            <Monitor className="h-4 w-4" />
            <span>{t('confirm.otherPlatforms', { count: others.length })}</span>
            <DisclosureArrow open={showOthers} />
          </button>
          {showOthers && <PlatformSelectorCompact availablePlatforms={others} {...shared} />}
        </div>
      )}
      <ChoosePlatformsButton />
    </div>
  );
}

interface CopyDetailsSectionProps {
  platforms: Platform[];
  selectedPlatforms: PlatformSelection[];
  details: CopyDetails;
  onChange: (details: CopyDetails) => void;
  disabled?: boolean;
}

/** Ownership status, acquired date and hours of each selected Copy, folded away at first. */
export function CopyDetailsSection({
  platforms,
  selectedPlatforms,
  details,
  onChange,
  disabled = false,
}: CopyDetailsSectionProps) {
  const { t } = useTranslation('games');
  const [open, setOpen] = useState(false);

  /** The Copy's name, e.g. "PC (Windows) / Steam". */
  const label = (selection: PlatformSelection): string => {
    const platform = platforms.find((p) => p.name === selection.platform);
    if (!platform) return selection.platform;
    const storefront = platform.storefronts?.find((sf) => sf.name === selection.storefront);
    return storefront
      ? t('platformSlashStorefront', {
          platform: platform.display_name,
          storefront: storefront.display_name,
        })
      : platform.display_name;
  };

  return (
    <div className="space-y-4">
      <div className="space-y-1.5">
        <button
          type="button"
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          disabled={disabled}
          className="flex min-h-6 items-center gap-2 text-left text-heading-md w-full"
        >
          <Clock className="h-5 w-5" />
          {t('confirm.detailsTitle')}
          <DisclosureArrow open={open} />
        </button>
        <p className="text-sm text-muted-foreground">{t('confirm.detailsHint')}</p>
      </div>
      {open &&
        selectedPlatforms.map((s) => (
          <PlatformDetailFields
            key={s.key}
            label={label(s)}
            value={details[s.key] ?? DEFAULT_COPY_DETAIL}
            onChange={(next) => onChange({ ...details, [s.key]: next })}
            disabled={disabled}
          />
        ))}
    </div>
  );
}
