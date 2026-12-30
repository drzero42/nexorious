import { useEffect, useRef, useState, type ChangeEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Gamepad2, Loader2, Pencil, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { errorText } from '@/api/error-text';
import { Button } from '@/components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip';
import { useRemoveCustomCover, useSetCustomCover } from '@/hooks';
import { getCoverUrl } from '@/lib/game-utils';
import type { UserGame } from '@/types';

// What the server accepts (internal/customcover).
const ACCEPTED_TYPES = 'image/jpeg,image/png,image/webp';
const MAX_BYTES = 10 * 1024 * 1024;
const MAX_LABEL = '10 MB';

/** The Change cover pencil on a game's cover, and the dialog it opens. */
export function ChangeCoverDialog({ game }: { game: UserGame }) {
  const { t } = useTranslation('games');
  const [open, setOpen] = useState(false);

  return (
    <>
      <TooltipProvider delayDuration={200}>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="overlay"
              size="icon-sm"
              onClick={() => setOpen(true)}
              aria-label={t('detail.cover.change')}
            >
              <Pencil aria-hidden="true" />
            </Button>
          </TooltipTrigger>
          <TooltipContent aria-hidden="true">{t('detail.cover.change')}</TooltipContent>
        </Tooltip>
      </TooltipProvider>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <CoverForm game={game} onDone={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}

// Mounted with the dialog, so each opening starts without a chosen file.
function CoverForm({ game, onDone }: { game: UserGame; onDone: () => void }) {
  const { t } = useTranslation(['games', 'errors']);
  const fileInput = useRef<HTMLInputElement>(null);
  const [chosen, setChosen] = useState<{ file: File; url: string } | null>(null);
  const setCover = useSetCustomCover();
  const removeCover = useRemoveCustomCover();
  const isSaving = setCover.isPending || removeCover.isPending;

  useEffect(() => {
    if (!chosen) return;
    return () => URL.revokeObjectURL(chosen.url);
  }, [chosen]);

  const handleChoose = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    // So choosing the same file again is a change.
    e.target.value = '';
    if (!file) return;
    if (file.size > MAX_BYTES) {
      toast.error(t('file_too_large', { ns: 'errors', size: MAX_LABEL }));
      return;
    }
    setChosen({ file, url: URL.createObjectURL(file) });
  };

  const handleSave = async () => {
    if (!chosen) return;
    try {
      await setCover.mutateAsync({ userGameId: game.id, file: chosen.file });
    } catch (err) {
      toast.error(errorText(err, t('detail.cover.saveFailed')));
      return;
    }
    onDone();
  };

  const handleRemove = async () => {
    try {
      await removeCover.mutateAsync(game.id);
    } catch (err) {
      toast.error(errorText(err, t('detail.cover.removeFailed')));
      return;
    }
    onDone();
  };

  const shown = chosen?.url ?? getCoverUrl(game);

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('detail.cover.change')}</DialogTitle>
        <DialogDescription>{t('detail.cover.description', { size: MAX_LABEL })}</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col items-center gap-4">
        <div className="aspect-[3/4] w-48 overflow-hidden rounded-lg bg-tile text-tile-foreground shadow-[inset_0_0_0_1px_var(--edge)]">
          {shown ? (
            <img
              src={shown}
              alt={game.game.title}
              className="h-full w-full object-cover object-center"
            />
          ) : (
            <div className="flex h-full w-full flex-col items-center justify-center gap-1">
              <Gamepad2 className="h-8 w-8" aria-hidden="true" />
              <p className="text-caption">{t('detail.noCover')}</p>
            </div>
          )}
        </div>
        <input
          ref={fileInput}
          type="file"
          accept={ACCEPTED_TYPES}
          aria-label={t('detail.cover.file')}
          onChange={handleChoose}
          className="hidden"
          disabled={isSaving}
        />
        <Button variant="outline" onClick={() => fileInput.current?.click()} disabled={isSaving}>
          <Upload className="h-4 w-4" aria-hidden="true" />
          {t('detail.cover.choose')}
        </Button>
      </div>
      <DialogFooter>
        {game.cover_source === 'custom' && (
          <Button
            variant="outline"
            className="sm:mr-auto"
            onClick={() => void handleRemove()}
            disabled={isSaving}
          >
            {t('detail.cover.remove')}
          </Button>
        )}
        <Button onClick={() => void handleSave()} disabled={!chosen || isSaving}>
          {setCover.isPending && <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />}
          {t('detail.cover.save')}
        </Button>
      </DialogFooter>
    </>
  );
}
