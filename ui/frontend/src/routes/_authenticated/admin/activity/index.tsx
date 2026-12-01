import { useState, useEffect, useMemo, Fragment } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useAuth } from '@/providers';
import { useAdminEvents } from '@/hooks/use-events';
import { useEventTypes } from '@/hooks/use-notifications';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Badge } from '@/components/ui/badge';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { Activity, ChevronDown, ChevronRight } from 'lucide-react';
import { dayRangeToUTC, isRangeInverted } from '@/lib/date-range';
import type { AdminEventFilters } from '@/types';
import type { EventTypeMeta } from '@/api/notifications';
import { useDateFormat } from '@/hooks';
import { useEventTypeText } from '@/hooks/use-event-type-text';
import { useTranslation } from 'react-i18next';
import { i18n } from '@/i18n';

export const Route = createFileRoute('/_authenticated/admin/activity/')({
  head: () => ({ meta: [{ title: i18n.t('activity.pageTitle', { ns: 'admin' }) }] }),
  component: AdminActivityPage,
});

const ALL = 'all';

function AdminActivityPage() {
  const { t } = useTranslation('admin');
  const { eventTypeLabel, categoryName } = useEventTypeText();
  const { formatDateTime } = useDateFormat();
  const navigate = useNavigate();
  const { user: currentUser } = useAuth();

  useEffect(() => {
    if (currentUser && !currentUser.isAdmin) {
      navigate({ to: '/dashboard', replace: true });
    }
  }, [currentUser, navigate]);

  const [categoryId, setCategoryId] = useState<string>(ALL);
  const [scope, setScope] = useState<string>(ALL);
  const [user, setUser] = useState<string>('');
  const [expanded, setExpanded] = useState<string | null>(null);
  const [typeFilter, setTypeFilter] = useState<string>(ALL);
  const [since, setSince] = useState<string>('');
  const [until, setUntil] = useState<string>('');

  const { data: eventTypes } = useEventTypes();
  // One entry per category ID, in registry order.
  const categories = useMemo(() => {
    const byId = new Map<string, EventTypeMeta>();
    for (const m of eventTypes ?? []) if (!byId.has(m.category_id)) byId.set(m.category_id, m);
    return Array.from(byId.values());
  }, [eventTypes]);

  const typeOptions = useMemo(() => {
    const all = eventTypes ?? [];
    return categoryId === ALL ? all : all.filter((m) => m.category_id === categoryId);
  }, [eventTypes, categoryId]);

  const filters: AdminEventFilters = useMemo(() => {
    const range = dayRangeToUTC(since, until);
    return {
      type: typeFilter === ALL ? undefined : typeFilter,
      categoryId: typeFilter === ALL && categoryId !== ALL ? categoryId : undefined,
      scope: scope === ALL ? undefined : (scope as 'user' | 'admin'),
      user: user.trim() || undefined,
      since: range.since,
      until: range.until,
    };
  }, [typeFilter, categoryId, scope, user, since, until]);

  const rangeInverted = isRangeInverted(since, until);

  const { data, isLoading, isError, fetchNextPage, hasNextPage, isFetchingNextPage } =
    useAdminEvents(filters, !rangeInverted);

  const events = useMemo(() => (data?.pages ?? []).flatMap((p) => p.events), [data]);

  return (
    <div className="container mx-auto p-6 space-y-6">
      <div className="flex items-center gap-2">
        <Activity className="h-6 w-6" />
        <h1 className="text-2xl font-bold">{t('activity.title')}</h1>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('activity.cardTitle')}</CardTitle>
          <CardDescription>{t('activity.cardDescription')}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="flex flex-wrap gap-3">
            <Select
              value={categoryId}
              onValueChange={(v) => {
                setCategoryId(v);
                setTypeFilter(ALL);
                setExpanded(null);
              }}
            >
              <SelectTrigger className="w-48">
                <SelectValue placeholder={t('activity.category')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>{t('activity.allCategories')}</SelectItem>
                {categories.map((c) => (
                  <SelectItem key={c.category_id} value={c.category_id}>
                    {categoryName(c)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Select
              value={typeFilter}
              onValueChange={(v) => {
                setTypeFilter(v);
                setExpanded(null);
              }}
            >
              <SelectTrigger className="w-56">
                <SelectValue placeholder={t('activity.type')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>{t('activity.allTypes')}</SelectItem>
                {typeOptions.map((m) => (
                  <SelectItem key={m.type} value={m.type}>
                    {eventTypeLabel(m)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Select
              value={scope}
              onValueChange={(v) => {
                setScope(v);
                setExpanded(null);
              }}
            >
              <SelectTrigger className="w-40">
                <SelectValue placeholder={t('activity.scope')} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={ALL}>{t('activity.allScopes')}</SelectItem>
                <SelectItem value="user">{t('activity.scopeUser')}</SelectItem>
                <SelectItem value="admin">{t('activity.scopeAdmin')}</SelectItem>
              </SelectContent>
            </Select>

            <Input
              className="w-56"
              placeholder={t('activity.userFilter')}
              value={user}
              onChange={(e) => {
                setUser(e.target.value);
                setExpanded(null);
              }}
            />
            <div
              role="group"
              aria-labelledby="activity-date-range-label"
              className="flex items-center gap-2 rounded-md border px-3"
            >
              <span
                id="activity-date-range-label"
                className="text-sm text-muted-foreground whitespace-nowrap"
              >
                {t('activity.dateRange')}
              </span>
              <Label htmlFor="activity-since" className="text-sm">
                {t('activity.from')}
              </Label>
              <Input
                id="activity-since"
                type="date"
                aria-label={t('activity.fromDate')}
                className="w-36 border-0 shadow-none focus-visible:ring-0"
                value={since}
                max={until || undefined}
                onChange={(e) => {
                  setSince(e.target.value);
                  setExpanded(null);
                }}
              />
              <span aria-hidden="true" className="text-muted-foreground">
                –
              </span>
              <Label htmlFor="activity-until" className="text-sm">
                {t('activity.to')}
              </Label>
              <Input
                id="activity-until"
                type="date"
                aria-label={t('activity.toDate')}
                className="w-36 border-0 shadow-none focus-visible:ring-0"
                value={until}
                min={since || undefined}
                onChange={(e) => {
                  setUntil(e.target.value);
                  setExpanded(null);
                }}
              />
            </div>
          </div>

          {rangeInverted ? (
            <p className="text-sm text-destructive">{t('activity.rangeInverted')}</p>
          ) : isError ? (
            <p className="text-sm text-destructive">{t('activity.loadFailed')}</p>
          ) : isLoading ? (
            <div className="space-y-2">
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-10 w-full" />
            </div>
          ) : events.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('activity.noEvents')}</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-8" />
                  <TableHead>{t('activity.columns.type')}</TableHead>
                  <TableHead>{t('activity.columns.when')}</TableHead>
                  <TableHead>{t('activity.columns.user')}</TableHead>
                  <TableHead>{t('activity.columns.detail')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {events.map((e) => (
                  <Fragment key={e.id}>
                    <TableRow
                      className="cursor-pointer"
                      onClick={() => setExpanded(expanded === e.id ? null : e.id)}
                    >
                      <TableCell>
                        {expanded === e.id ? (
                          <ChevronDown className="h-4 w-4" />
                        ) : (
                          <ChevronRight className="h-4 w-4" />
                        )}
                      </TableCell>
                      <TableCell>
                        <div className="flex flex-col gap-1">
                          <span className="font-medium">{e.title}</span>
                          {e.categoryId && (
                            <Badge variant="secondary" className="w-fit">
                              {categoryName({ category_id: e.categoryId, category: e.category })}
                            </Badge>
                          )}
                        </div>
                      </TableCell>
                      <TableCell title={e.occurredAt}>{formatDateTime(e.occurredAt)}</TableCell>
                      <TableCell>{e.actorUsername ?? '—'}</TableCell>
                      <TableCell className="max-w-md truncate">{e.body}</TableCell>
                    </TableRow>
                    {expanded === e.id && (
                      <TableRow>
                        <TableCell colSpan={5} className="bg-muted/40">
                          <div className="space-y-2">
                            <pre className="whitespace-pre-wrap text-sm">{e.body}</pre>
                            <pre className="overflow-x-auto rounded bg-background p-2 text-xs">
                              {JSON.stringify(e.payload, null, 2)}
                            </pre>
                          </div>
                        </TableCell>
                      </TableRow>
                    )}
                  </Fragment>
                ))}
              </TableBody>
            </Table>
          )}

          {hasNextPage && (
            <Button variant="outline" onClick={() => fetchNextPage()} disabled={isFetchingNextPage}>
              {isFetchingNextPage ? t('activity.loading') : t('activity.loadMore')}
            </Button>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
