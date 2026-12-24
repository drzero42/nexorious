import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import { useIgnoredItems, useRestoreSmell } from '@/hooks';
import type { IgnoredItem } from '@/api/library-health';

export interface IgnoredItemsProps {
  checkID: string;
}

export function IgnoredItems({ checkID }: IgnoredItemsProps) {
  const { t } = useTranslation(['collections', 'common']);
  const [page, setPage] = useState(1);
  const { data, isLoading, isFetching } = useIgnoredItems(checkID, page, true);
  const restore = useRestoreSmell();

  if (isLoading)
    return (
      <p className="text-sm text-muted-foreground">{t('libraryHealth.ignoredList.loading')}</p>
    );

  const items = data?.items ?? [];
  const pages = data?.pages ?? 0;
  const total = data?.total ?? 0;
  if (items.length === 0) {
    return <p className="text-sm text-muted-foreground">{t('libraryHealth.ignoredList.empty')}</p>;
  }

  // An Ignore of a storefront entry is restored by its entry, not its game.
  const handleRestore = (it: IgnoredItem) => {
    const targets = it.external_game_id
      ? { externalGameIds: [it.external_game_id] }
      : { userGameIds: [it.user_game_id] };
    void restore.mutateAsync({ checkID, ...targets }).then(() => {
      // Restoring the last item on a page past the first would leave an empty
      // page that reads as "No ignored games"; step back instead.
      if (items.length === 1 && page > 1) setPage(page - 1);
    });
  };

  return (
    <div>
      <p className="mb-2 text-sm text-muted-foreground">
        {t('libraryHealth.ignoredList.count', { count: total })}
      </p>
      <ul className="divide-y rounded-md border">
        {items.map((it: IgnoredItem) => (
          <li
            key={it.external_game_id ?? it.user_game_id}
            className="flex items-center justify-between px-3 py-2"
          >
            <span className="text-sm">
              {it.title}
              {it.external_game_id && (
                <span className="block text-muted-foreground">
                  {t('libraryHealth.storeMatch.storeSays', {
                    storefront: it.storefront_name ?? it.storefront ?? '',
                    entry: it.external_title ?? '',
                    game: it.store_igdb_title ?? '',
                  })}
                </span>
              )}
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={restore.isPending}
              onClick={() => handleRestore(it)}
            >
              {t('libraryHealth.ignoredList.restore')}
            </Button>
          </li>
        ))}
      </ul>
      {pages > 1 && (
        <div className="mt-2 flex items-center justify-between">
          <Button
            size="sm"
            variant="outline"
            disabled={page <= 1 || isFetching}
            onClick={() => setPage((p) => Math.max(1, p - 1))}
          >
            {t('previous', { ns: 'common' })}
          </Button>
          <span className="text-sm text-muted-foreground">
            {t('page', { ns: 'common', page, pages })}
          </span>
          <Button
            size="sm"
            variant="outline"
            disabled={page >= pages || isFetching}
            onClick={() => setPage((p) => p + 1)}
          >
            {t('next', { ns: 'common' })}
          </Button>
        </div>
      )}
    </div>
  );
}
