import { useState, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { toast } from 'sonner';
import { ColorPicker, COLOR_PALETTE } from '@/components/ui/color-picker';
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Skeleton } from '@/components/ui/skeleton';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from '@/components/ui/dialog';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';
import {
  Tag as TagIcon,
  Plus,
  Search,
  ArrowUpDown,
  Pencil,
  Trash2,
  Loader2,
  CheckCircle,
  XCircle,
  BarChart3,
  TrendingUp,
} from 'lucide-react';
import { DEFAULT_TAG_COLOR } from '@/components/ui/tag-selector';
import { useAllTags, useCreateTag, useUpdateTag, useDeleteTag, useDateFormat } from '@/hooks';
import { errorText } from '@/api/error-text';
import { i18n } from '@/i18n';
import type { Tag } from '@/types';

export const Route = createFileRoute('/_authenticated/tags')({
  head: () => ({ meta: [{ title: i18n.t('tags.pageTitle', { ns: 'collections' }) }] }),
  component: TagsPage,
});

type SortField = 'name' | 'usage' | 'created';
type SortOrder = 'asc' | 'desc';

function TagsPageSkeleton() {
  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <Skeleton className="mb-2 h-8 w-48" />
          <Skeleton className="h-4 w-96" />
        </div>
        <Skeleton className="h-10 w-32" />
      </div>
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-5">
        {[1, 2, 3, 4, 5].map((i) => (
          <Skeleton key={i} className="h-24" />
        ))}
      </div>
      <Card>
        <CardContent className="pt-6">
          <div className="flex gap-4">
            <Skeleton className="h-10 flex-1" />
            <Skeleton className="h-10 w-40" />
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardContent className="pt-6">
          <div className="space-y-4">
            {[1, 2, 3, 4, 5].map((i) => (
              <div key={i} className="flex items-center gap-4">
                <Skeleton className="h-6 w-6 rounded-full" />
                <Skeleton className="h-4 flex-1" />
                <Skeleton className="h-6 w-16" />
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
    </div>
  );
}

interface TagFormData {
  name: string;
  color: string;
}

const initialFormData: TagFormData = {
  name: '',
  color: '#6B7280',
};

function TagsPage() {
  const { t } = useTranslation(['collections', 'common']);
  const navigate = useNavigate();
  const { formatDate } = useDateFormat();
  const { data: tags, isLoading, error, refetch } = useAllTags();
  const createTagMutation = useCreateTag();
  const updateTagMutation = useUpdateTag();
  const deleteTagMutation = useDeleteTag();

  // UI State
  const [searchQuery, setSearchQuery] = useState('');
  const [sortField, setSortField] = useState<SortField>('name');
  const [sortOrder, setSortOrder] = useState<SortOrder>('asc');

  // Modal State
  const [showCreateDialog, setShowCreateDialog] = useState(false);
  const [showEditDialog, setShowEditDialog] = useState(false);
  const [showDeleteDialog, setShowDeleteDialog] = useState(false);
  const [selectedTag, setSelectedTag] = useState<Tag | null>(null);
  const [formData, setFormData] = useState<TagFormData>(initialFormData);

  // Computed stats
  const stats = useMemo(() => {
    if (!tags) return { total: 0, used: 0, unused: 0, totalUsage: 0, avgUsage: '0' };
    const total = tags.length;
    const used = tags.filter((t) => (t.game_count ?? 0) > 0).length;
    const unused = total - used;
    const totalUsage = tags.reduce((sum, t) => sum + (t.game_count ?? 0), 0);
    const avgUsage = total > 0 ? (totalUsage / total).toFixed(1) : '0';
    return { total, used, unused, totalUsage, avgUsage };
  }, [tags]);

  // Filtered and sorted tags
  const filteredTags = useMemo(() => {
    if (!tags) return [];
    let result = [...tags];

    // Filter by search
    if (searchQuery.trim()) {
      const query = searchQuery.toLowerCase();
      result = result.filter((tag) => tag.name.toLowerCase().includes(query));
    }

    // Sort
    result.sort((a, b) => {
      let comparison = 0;
      switch (sortField) {
        case 'name':
          comparison = a.name.localeCompare(b.name);
          break;
        case 'usage':
          comparison = (a.game_count ?? 0) - (b.game_count ?? 0);
          break;
        case 'created':
          comparison = new Date(a.created_at).getTime() - new Date(b.created_at).getTime();
          break;
      }
      return sortOrder === 'asc' ? comparison : -comparison;
    });

    return result;
  }, [tags, searchQuery, sortField, sortOrder]);

  // Suggest a color not yet used
  const suggestColor = () => {
    if (!tags) return COLOR_PALETTE[0];
    const usedColors = new Set(tags.map((t) => t.color));
    return COLOR_PALETTE.find((c) => !usedColors.has(c)) ?? COLOR_PALETTE[0];
  };

  // Handlers
  const handleTagClick = (tag: Tag) => {
    navigate({ to: '/games', search: { tag: tag.id } });
  };

  const handleOpenCreate = () => {
    setFormData({ ...initialFormData, color: suggestColor() });
    setShowCreateDialog(true);
  };

  const handleOpenEdit = (tag: Tag) => {
    setSelectedTag(tag);
    setFormData({
      name: tag.name,
      color: tag.color ?? DEFAULT_TAG_COLOR,
    });
    setShowEditDialog(true);
  };

  const handleOpenDelete = (tag: Tag) => {
    setSelectedTag(tag);
    setShowDeleteDialog(true);
  };

  const handleCreate = async () => {
    if (!formData.name.trim()) {
      toast.error(t('tags.nameRequired'));
      return;
    }

    try {
      await createTagMutation.mutateAsync({
        name: formData.name.trim(),
        color: formData.color,
      });
      toast.success(t('tags.created'));
      setShowCreateDialog(false);
      setFormData(initialFormData);
    } catch (err) {
      const message = errorText(err, t('tags.createFailed'));
      toast.error(message);
    }
  };

  const handleUpdate = async () => {
    if (!selectedTag || !formData.name.trim()) {
      toast.error(t('tags.nameRequired'));
      return;
    }

    try {
      await updateTagMutation.mutateAsync({
        id: selectedTag.id,
        data: {
          name: formData.name.trim(),
          color: formData.color,
        },
      });
      toast.success(t('tags.updated'));
      setShowEditDialog(false);
      setSelectedTag(null);
      setFormData(initialFormData);
    } catch (err) {
      const message = errorText(err, t('tags.updateFailed'));
      toast.error(message);
    }
  };

  const handleDelete = async () => {
    if (!selectedTag) return;

    try {
      await deleteTagMutation.mutateAsync(selectedTag.id);
      toast.success(t('tags.deleted'));
      setShowDeleteDialog(false);
      setSelectedTag(null);
    } catch (err) {
      const message = errorText(err, t('tags.deleteFailed'));
      toast.error(message);
    }
  };

  const toggleSort = (field: SortField) => {
    if (sortField === field) {
      setSortOrder((prev) => (prev === 'asc' ? 'desc' : 'asc'));
    } else {
      setSortField(field);
      setSortOrder('asc');
    }
  };

  if (isLoading) {
    return <TagsPageSkeleton />;
  }

  if (error) {
    return (
      <div className="flex flex-col items-center justify-center py-12">
        <XCircle className="h-12 w-12 text-destructive" />
        <h2 className="mt-4 text-lg font-semibold">{t('tags.loadFailed')}</h2>
        <p className="text-muted-foreground">{errorText(error, t('loadFailedHint'))}</p>
        <Button onClick={() => refetch()} className="mt-4">
          {t('tryAgain')}
        </Button>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="flex items-center gap-2 text-2xl font-bold">
            <TagIcon className="h-6 w-6" />
            {t('tags.heading')}
          </h1>
          <p className="text-muted-foreground">{t('tags.subtitle')}</p>
        </div>
        <Button onClick={handleOpenCreate}>
          <Plus className="mr-2 h-4 w-4" />
          {t('tags.create')}
        </Button>
      </div>

      {/* Stats Cards */}
      <div className="grid grid-cols-2 gap-4 sm:grid-cols-5">
        <Card>
          <CardContent className="pt-6">
            <div className="flex items-center gap-3">
              <TagIcon className="h-5 w-5 text-muted-foreground" />
              <div>
                <p className="text-sm text-muted-foreground">{t('tags.stats.total')}</p>
                <p className="text-2xl font-bold">{stats.total}</p>
              </div>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-6">
            <div className="flex items-center gap-3">
              <CheckCircle className="h-5 w-5 text-green-500" />
              <div>
                <p className="text-sm text-muted-foreground">{t('tags.stats.used')}</p>
                <p className="text-2xl font-bold">{stats.used}</p>
              </div>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-6">
            <div className="flex items-center gap-3">
              <XCircle className="h-5 w-5 text-muted-foreground" />
              <div>
                <p className="text-sm text-muted-foreground">{t('tags.stats.unused')}</p>
                <p className="text-2xl font-bold">{stats.unused}</p>
              </div>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-6">
            <div className="flex items-center gap-3">
              <BarChart3 className="h-5 w-5 text-blue-500" />
              <div>
                <p className="text-sm text-muted-foreground">{t('tags.stats.totalUsage')}</p>
                <p className="text-2xl font-bold">{stats.totalUsage}</p>
              </div>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardContent className="pt-6">
            <div className="flex items-center gap-3">
              <TrendingUp className="h-5 w-5 text-purple-500" />
              <div>
                <p className="text-sm text-muted-foreground">{t('tags.stats.average')}</p>
                <p className="text-2xl font-bold">{stats.avgUsage}</p>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Search and Sort Controls */}
      <Card>
        <CardContent className="pt-6">
          <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
            <div className="relative flex-1">
              <Search className="absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                placeholder={t('tags.searchPlaceholder')}
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-9"
              />
            </div>
            <div className="flex items-center gap-2">
              <span className="text-sm text-muted-foreground">{t('tags.sortBy')}</span>
              <div className="flex rounded-md border">
                <Button
                  variant={sortField === 'name' ? 'secondary' : 'ghost'}
                  size="sm"
                  className="rounded-r-none"
                  onClick={() => toggleSort('name')}
                >
                  {t('tags.sort.name')}
                  {sortField === 'name' && <ArrowUpDown className="ml-1 h-3 w-3" />}
                </Button>
                <Button
                  variant={sortField === 'usage' ? 'secondary' : 'ghost'}
                  size="sm"
                  className="rounded-none border-x"
                  onClick={() => toggleSort('usage')}
                >
                  {t('tags.sort.usage')}
                  {sortField === 'usage' && <ArrowUpDown className="ml-1 h-3 w-3" />}
                </Button>
                <Button
                  variant={sortField === 'created' ? 'secondary' : 'ghost'}
                  size="sm"
                  className="rounded-l-none"
                  onClick={() => toggleSort('created')}
                >
                  {t('tags.sort.created')}
                  {sortField === 'created' && <ArrowUpDown className="ml-1 h-3 w-3" />}
                </Button>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Tags List */}
      <Card>
        <CardHeader>
          <CardTitle>{t('tags.listTitle', { total: filteredTags.length })}</CardTitle>
          <CardDescription>{t('tags.listHint')}</CardDescription>
        </CardHeader>
        <CardContent>
          {filteredTags.length === 0 ? (
            <div className="py-12 text-center">
              {searchQuery ? (
                <>
                  <Search className="mx-auto h-12 w-12 text-muted-foreground" />
                  <h3 className="mt-2 font-medium">{t('tags.noResults')}</h3>
                  <p className="text-sm text-muted-foreground">
                    {t('tags.noResultsHint', { query: searchQuery })}
                  </p>
                </>
              ) : (
                <>
                  <TagIcon className="mx-auto h-12 w-12 text-muted-foreground" />
                  <h3 className="mt-2 font-medium">{t('tags.empty')}</h3>
                  <p className="text-sm text-muted-foreground">{t('tags.emptyHint')}</p>
                  <Button onClick={handleOpenCreate} className="mt-4">
                    {t('tags.createFirst')}
                  </Button>
                </>
              )}
            </div>
          ) : (
            <div className="divide-y">
              {filteredTags.map((tag) => (
                <div
                  key={tag.id}
                  className="flex items-center justify-between py-4 transition-colors hover:bg-muted/50"
                >
                  <button
                    type="button"
                    className="flex flex-1 items-center gap-4 text-left"
                    onClick={() => handleTagClick(tag)}
                  >
                    <div
                      className="h-6 w-6 shrink-0 rounded-full border"
                      style={{ backgroundColor: tag.color ?? DEFAULT_TAG_COLOR }}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{tag.name}</span>
                        {(tag.game_count ?? 0) > 0 ? (
                          <span className="rounded-full bg-muted px-2 py-0.5 text-xs">
                            {t('tags.gameCount', { count: tag.game_count })}
                          </span>
                        ) : (
                          <span className="rounded-full bg-muted/50 px-2 py-0.5 text-xs text-muted-foreground">
                            {t('tags.unused')}
                          </span>
                        )}
                      </div>
                      <p className="text-xs text-muted-foreground">
                        {t('tags.createdOn', { date: formatDate(tag.created_at) })}
                      </p>
                    </div>
                  </button>
                  <div className="flex items-center gap-2">
                    <Button variant="ghost" size="sm" onClick={() => handleOpenEdit(tag)}>
                      <Pencil className="h-4 w-4" />
                      <span className="sr-only">{t('edit')}</span>
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => handleOpenDelete(tag)}>
                      <Trash2 className="h-4 w-4 text-destructive" />
                      <span className="sr-only">{t('delete')}</span>
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Create Tag Dialog */}
      <Dialog open={showCreateDialog} onOpenChange={setShowCreateDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('tags.createDialog.title')}</DialogTitle>
            <DialogDescription>{t('tags.createDialog.description')}</DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="tag-name">{t('tags.name')}</Label>
              <Input
                id="tag-name"
                value={formData.name}
                onChange={(e) => setFormData((prev) => ({ ...prev, name: e.target.value }))}
                placeholder={t('tags.namePlaceholder')}
                maxLength={100}
              />
            </div>
            <div className="space-y-2">
              <Label>{t('tags.color')}</Label>
              <ColorPicker
                value={formData.color}
                onChange={(color) => setFormData((prev) => ({ ...prev, color }))}
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setShowCreateDialog(false)}>
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button onClick={handleCreate} disabled={createTagMutation.isPending}>
              {createTagMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('tags.createDialog.submit')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Edit Tag Dialog */}
      <Dialog open={showEditDialog} onOpenChange={setShowEditDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('tags.editDialog.title')}</DialogTitle>
            <DialogDescription>{t('tags.editDialog.description')}</DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="edit-tag-name">{t('tags.name')}</Label>
              <Input
                id="edit-tag-name"
                value={formData.name}
                onChange={(e) => setFormData((prev) => ({ ...prev, name: e.target.value }))}
                placeholder={t('tags.namePlaceholder')}
                maxLength={100}
              />
            </div>
            <div className="space-y-2">
              <Label>{t('tags.color')}</Label>
              <ColorPicker
                value={formData.color}
                onChange={(color) => setFormData((prev) => ({ ...prev, color }))}
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setShowEditDialog(false)}>
              {t('cancel', { ns: 'common' })}
            </Button>
            <Button onClick={handleUpdate} disabled={updateTagMutation.isPending}>
              {updateTagMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('tags.editDialog.submit')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirmation Dialog */}
      <AlertDialog open={showDeleteDialog} onOpenChange={setShowDeleteDialog}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('tags.deleteDialog.title')}</AlertDialogTitle>
            <AlertDialogDescription>
              {selectedTag && (selectedTag.game_count ?? 0) > 0
                ? t('tags.deleteDialog.bodyWithGames', {
                    name: selectedTag.name,
                    count: selectedTag.game_count,
                  })
                : t('tags.deleteDialog.body', { name: selectedTag?.name })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('cancel', { ns: 'common' })}</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDelete}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteTagMutation.isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
              {t('delete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
