import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { Trans, useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Loader2, RefreshCw } from 'lucide-react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { ApiErrorException } from '@/api/client';
import { errorText } from '@/api/error-text';
import { i18n } from '@/i18n';
import { useHandOverBattleNet, useStorefront } from '@/hooks';
import { useHandoff } from '@/lib/browser-helper';
import { helpLinkProps, helpLinks } from '@/lib/help-links';
import {
  BATTLE_NET_ACCOUNT_URL,
  BATTLE_NET_CLASSIC_GAMES_URL,
  BATTLE_NET_GAMES_AND_SUBS_URL,
  SyncStorefront,
} from '@/types';
import { HandoffControls, helpMarkup } from './connection';

// Either box may stay empty, but not both.
const handOverSchema = z
  .object({ gamesAndSubs: z.string(), classicGames: z.string() })
  .refine((texts) => texts.gamesAndSubs.trim() !== '' || texts.classicGames.trim() !== '', {
    path: ['gamesAndSubs'],
    error: () => i18n.t('cards.battleNet.nothingPasted', { ns: 'sync' }),
  });

type HandOverForm = z.infer<typeof handOverSchema>;

// The box a refused text was pasted in, by the server's error code.
const FIELD_BY_CODE: Record<string, keyof HandOverForm> = {
  battle_net_games_and_subs_invalid: 'gamesAndSubs',
  battle_net_classic_games_invalid: 'classicGames',
  battle_net_nothing_handed_over: 'gamesAndSubs',
};

/**
 * The two lists in what the Browser helper hands over, which holds them
 * under the names the hand-over route takes; null when it is anything else.
 */
function handedOverLists(value: string): HandOverForm | null {
  let lists: unknown;
  try {
    lists = JSON.parse(value);
  } catch {
    return null;
  }
  if (typeof lists !== 'object' || lists === null) return null;
  const { games_and_subs: gamesAndSubs, classic_games: classicGames } = lists as Record<
    string,
    unknown
  >;
  if (typeof gamesAndSubs !== 'string' || typeof classicGames !== 'string') return null;
  return { gamesAndSubs, classicGames };
}

const boxClassName =
  'block min-h-24 w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-xs placeholder:text-muted-foreground aria-invalid:border-destructive disabled:cursor-not-allowed disabled:opacity-50';

/**
 * Battle.net has no Connection: its sync starts here, from the text of two
 * pages the user's own browser shows, and never by itself. A paired Browser
 * helper that knows Battle.net reads the two pages in a Handoff; otherwise
 * the user pastes them.
 */
export function BattleNetHandOverCard({ isSyncing }: { isSyncing: boolean }) {
  const { t } = useTranslation('sync');
  const { data: info } = useStorefront(SyncStorefront.BATTLE_NET);
  const service = info?.display_name ?? 'Battle.net';
  const handOver = useHandOverBattleNet();
  const {
    register,
    handleSubmit,
    reset,
    setError,
    formState: { errors },
  } = useForm<HandOverForm>({
    resolver: zodResolver(handOverSchema),
    defaultValues: { gamesAndSubs: '', classicGames: '' },
  });

  const handoff = useHandoff(SyncStorefront.BATTLE_NET);

  const syncing = isSyncing || handOver.isPending;
  const busy = syncing || handoff.running;

  const startSync = async (texts: HandOverForm) => {
    await handOver.mutateAsync(texts);
    toast.success(t('storefront.syncStarted', { name: service }));
    reset();
  };

  const startHandoff = () =>
    handoff.start((value) => {
      const lists = handedOverLists(value);
      if (!lists) {
        toast.error(t('browserHelper.gamesFailed'));
        return;
      }
      // Nothing was pasted: a refused list belongs to no box, and its error
      // tells how to paste, so the Handoff's own line is shown instead.
      startSync(lists).catch((err: unknown) => {
        const refusedList = err instanceof ApiErrorException && err.code && FIELD_BY_CODE[err.code];
        toast.error(
          refusedList
            ? t('browserHelper.gamesFailed')
            : errorText(err, t('storefront.syncStartFailed')),
        );
      });
    });

  const onSubmit = async (data: HandOverForm) => {
    try {
      await startSync(data);
    } catch (err) {
      const message = errorText(err, t('storefront.syncStartFailed'));
      toast.error(message);
      const field = err instanceof ApiErrorException && err.code && FIELD_BY_CODE[err.code];
      if (field) setError(field, { message });
    }
  };

  const boxes: { field: keyof HandOverForm; label: string }[] = [
    { field: 'gamesAndSubs', label: t('cards.battleNet.gamesAndSubsLabel') },
    { field: 'classicGames', label: t('cards.battleNet.classicGamesLabel') },
  ];

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('cards.battleNet.title', { service })}</CardTitle>
        <CardDescription>
          {t('cards.battleNet.description')}{' '}
          <a
            href={helpLinks.battleNetSync}
            {...helpLinkProps}
            className="text-primary underline underline-offset-4"
          >
            {t('cards.battleNet.why')}
          </a>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <HandoffControls handoff={handoff} onStart={startHandoff} disabled={syncing} />
        <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
          {handoff.available && (
            <p className="text-sm text-muted-foreground">{t('cards.battleNet.orPaste')}</p>
          )}
          <ol className="list-outside list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
            <li>
              <Trans
                t={t}
                i18nKey="cards.battleNet.signIn"
                components={helpMarkup(BATTLE_NET_ACCOUNT_URL)}
              />
            </li>
            <li>
              <Trans
                t={t}
                i18nKey="cards.battleNet.openGamesAndSubs"
                components={helpMarkup(BATTLE_NET_GAMES_AND_SUBS_URL)}
              />
            </li>
            <li>
              <Trans
                t={t}
                i18nKey="cards.battleNet.openClassicGames"
                components={helpMarkup(BATTLE_NET_CLASSIC_GAMES_URL)}
              />
            </li>
          </ol>

          {boxes.map(({ field, label }) => (
            <div key={field} className="space-y-2">
              <Label htmlFor={`battle-net-${field}`}>{label}</Label>
              <textarea
                id={`battle-net-${field}`}
                className={boxClassName}
                autoComplete="off"
                spellCheck={false}
                aria-invalid={errors[field] ? true : undefined}
                aria-describedby={errors[field] ? `battle-net-${field}-error` : undefined}
                disabled={busy}
                {...register(field)}
              />
              {errors[field] && (
                <p id={`battle-net-${field}-error`} className="text-sm text-destructive">
                  {errors[field].message}
                </p>
              )}
            </div>
          ))}

          <p className="text-sm text-muted-foreground">{t('cards.battleNet.bothNote')}</p>

          <Button type="submit" disabled={busy}>
            {syncing ? (
              <>
                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                {t('serviceCard.syncing')}
              </>
            ) : (
              <>
                <RefreshCw className="mr-2 h-4 w-4" />
                {t('cards.battleNet.sync', { service })}
              </>
            )}
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}
