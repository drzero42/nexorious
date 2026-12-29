import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { IGDBSearch } from '@/components/games/igdb-search';
import { EditionChoice } from './edition-choice';
import { useTranslation } from 'react-i18next';
import type { ExternalGameEdition, IGDBGameCandidate, IGDBSearchShow } from '@/types';

interface IGDBMatchDialogProps {
  open: boolean;
  title?: string;
  initialQuery?: string;
  onClose: () => void;
  onSelect: (candidate: IGDBGameCandidate) => void;
  /**
   * When set, scopes the IGDB search to platforms IGDB tags for the given
   * external_game. Used by the sync pending-review manual-match flow
   * (issue #615).
   */
  externalGameId?: string;
  /**
   * The editions of the sync entry being matched. With more than one, the
   * dialog offers to match all of them (the default) or one alone (#1452).
   * Absent for import review.
   */
  editions?: ExternalGameEdition[];
  /** The chosen edition's id, or null for all editions. */
  editionId?: string | null;
  onEditionChange?: (editionId: string | null) => void;
  /**
   * The Games · DLC · All choice the search starts on, from what opens the
   * dialog (#2097). A choice made in the dialog is never remembered.
   */
  initialShow: IGDBSearchShow;
}

export function IGDBMatchDialog({
  open,
  title,
  initialQuery,
  onClose,
  onSelect,
  externalGameId,
  editions,
  editionId = null,
  onEditionChange,
  initialShow,
}: IGDBMatchDialogProps) {
  const { t } = useTranslation('sync');
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) onClose();
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{title ?? t('igdbMatch.title')}</DialogTitle>
        </DialogHeader>
        {editions && editions.length > 1 && onEditionChange && (
          <EditionChoice
            name="match-edition"
            editions={editions}
            value={editionId}
            onChange={onEditionChange}
          />
        )}
        <IGDBSearch
          onSelect={onSelect}
          autoFocus
          initialQuery={initialQuery}
          externalGameId={externalGameId}
          initialShow={initialShow}
        />
      </DialogContent>
    </Dialog>
  );
}
