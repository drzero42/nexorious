import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useUserGame } from '@/hooks';
import { useIsChangingUserGame } from '@/hooks/use-games';
import { GameEditForm } from '@/components/games/game-edit-form';
import { Button } from '@/components/ui/button';
import { Skeleton } from '@/components/ui/skeleton';
import { Card, CardContent } from '@/components/ui/card';
import { ArrowLeft } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';
import { navigateToGameReturn, useGameReturnBackText } from '@/lib/game-return';

export const Route = createFileRoute('/_authenticated/games/$id/edit')({
  head: () => ({ meta: [{ title: i18n.t('editPage.pageTitle', { ns: 'games' }) }] }),
  component: GameEditPage,
});

export function GameEditPage() {
  const { t } = useTranslation('games');
  const { id: gameId } = Route.useParams();
  const backText = useGameReturnBackText(gameId);
  const navigate = useNavigate();

  const { data: game, isLoading, error } = useUserGame(gameId);
  // The form starts from the game as it is, and saving it would undo these.
  const isChanging = useIsChangingUserGame(gameId);

  if (isLoading || isChanging) {
    return <GameEditSkeleton />;
  }

  if (error || !game) {
    return (
      <div className="text-center py-12">
        <div className="mx-auto max-w-md">
          <h1 className="mt-4 text-heading-lg">{t('notFound.title')}</h1>
          <p className="mt-2 text-sm text-muted-foreground">{t('notFound.body')}</p>
          <div className="mt-6">
            <Button onClick={() => navigateToGameReturn(navigate, gameId)}>
              <ArrowLeft className="mr-2 h-4 w-4" />
              {backText}
            </Button>
          </div>
        </div>
      </div>
    );
  }

  return <GameEditForm game={game} />;
}

function GameEditSkeleton() {
  return (
    <div className="space-y-6">
      <div className="space-y-2">
        <Skeleton className="h-8 w-24" />
        <div className="flex items-center justify-between gap-3">
          <Skeleton className="h-9 w-64" />
          <Skeleton className="h-9 w-36" />
        </div>
        <Skeleton className="h-4 w-32" />
      </div>
      <Card>
        <CardContent className="p-6">
          <Skeleton className="h-6 w-32 mb-4" />
          <div className="grid grid-cols-2 gap-4">
            <Skeleton className="h-10" />
            <Skeleton className="h-10" />
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardContent className="p-6">
          <Skeleton className="h-6 w-32 mb-4" />
          <Skeleton className="h-40" />
        </CardContent>
      </Card>
    </div>
  );
}
