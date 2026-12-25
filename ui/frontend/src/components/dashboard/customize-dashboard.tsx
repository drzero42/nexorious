import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from '@dnd-kit/core';
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import { GripVertical, SlidersHorizontal } from 'lucide-react';
import { toast } from 'sonner';
import { Button } from '@/components/ui/button';
import { Checkbox } from '@/components/ui/checkbox';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { useUpdateSettings } from '@/hooks/use-settings';
import { DASHBOARD_SECTION_TITLES, dashboardSections } from '@/lib/dashboard-sections';
import { cn } from '@/lib/utils';
import type { DashboardSectionState } from '@/types/settings';

interface CustomizeDashboardProps {
  /** The sections as saved; empty is the default. */
  saved: DashboardSectionState[];
}

/** The button and dialog that choose the dashboard's sections and their order. */
export function CustomizeDashboard({ saved }: CustomizeDashboardProps) {
  const { t } = useTranslation('games');
  const { mutate } = useUpdateSettings();
  const [open, setOpen] = useState(false);
  const [dragging, setDragging] = useState(false);
  // The list as last changed here, until its save ends: the dialog shows a
  // change at once, and the next change adds to it.
  const [unsaved, setUnsaved] = useState<DashboardSectionState[] | null>(null);
  const current = unsaved ?? saved;
  const sections = dashboardSections(current);
  const ids = sections.map((s) => s.section);

  const save = (next: DashboardSectionState[]) => {
    setUnsaved(next);
    mutate(
      { dashboardSections: next },
      {
        onError: () => toast.error(t('dashboard.customize.saveFailed')),
        // Runs for the latest change only.
        onSettled: () => setUnsaved(null),
      },
    );
  };

  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const handleDragEnd = ({ active, over }: DragEndEvent) => {
    setDragging(false);
    if (!over || active.id === over.id) return;
    const index = (id: typeof active.id) => sections.findIndex((s) => s.section === id);
    save(arrayMove(sections, index(active.id), index(over.id)));
  };

  return (
    <>
      <Button variant="outline" className="max-sm:w-9 max-sm:px-0" onClick={() => setOpen(true)}>
        <SlidersHorizontal className="h-4 w-4" aria-hidden="true" />
        <span className="max-sm:sr-only">{t('dashboard.customize.button')}</span>
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          className="max-w-md"
          // Escape during a keyboard drag cancels the drag, not the dialog.
          onEscapeKeyDown={(e) => dragging && e.preventDefault()}
        >
          <DialogHeader>
            <DialogTitle>{t('dashboard.customize.title')}</DialogTitle>
            <DialogDescription>{t('dashboard.customize.help')}</DialogDescription>
          </DialogHeader>
          <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            onDragStart={() => setDragging(true)}
            onDragCancel={() => setDragging(false)}
            onDragEnd={handleDragEnd}
          >
            <SortableContext items={ids} strategy={verticalListSortingStrategy}>
              <ul>
                {sections.map((s) => (
                  <SectionRow
                    key={s.section}
                    state={s}
                    onHiddenChange={(hidden) =>
                      save(sections.map((o) => (o.section === s.section ? { ...o, hidden } : o)))
                    }
                  />
                ))}
              </ul>
            </SortableContext>
          </DndContext>
          <DialogFooter>
            <Button variant="outline" disabled={current.length === 0} onClick={() => save([])}>
              {t('dashboard.customize.reset')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

interface SectionRowProps {
  state: DashboardSectionState;
  onHiddenChange: (hidden: boolean) => void;
}

function SectionRow({ state: { section, hidden }, onHiddenChange }: SectionRowProps) {
  const { t } = useTranslation('games');
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: section });
  const title = t(DASHBOARD_SECTION_TITLES[section]);
  const id = `dashboard-section-${section}`;
  return (
    <li
      ref={setNodeRef}
      // The list only sorts up and down.
      style={{ transform: CSS.Translate.toString(transform && { ...transform, x: 0 }), transition }}
      className={cn('flex items-center gap-2 bg-popover', isDragging && 'relative z-10')}
    >
      <button
        type="button"
        ref={setActivatorNodeRef}
        {...attributes}
        {...listeners}
        aria-label={t('dashboard.customize.move', { section: title })}
        className="flex h-9 w-9 shrink-0 cursor-grab touch-none items-center justify-center rounded-md text-muted-foreground hover:bg-accent active:cursor-grabbing"
      >
        <GripVertical className="h-4 w-4" />
      </button>
      <Checkbox
        id={id}
        checked={!hidden}
        onCheckedChange={(checked) => onHiddenChange(checked !== true)}
      />
      <Label htmlFor={id} className="flex min-h-9 flex-1 items-center">
        {title}
      </Label>
    </li>
  );
}
