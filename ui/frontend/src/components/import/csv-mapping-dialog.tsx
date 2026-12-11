import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PlayStatusSelectItems } from '@/components/status-select-items';
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@/components/ui/dialog';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select';
import { Switch } from '@/components/ui/switch';
import { Label } from '@/components/ui/label';
import { Button } from '@/components/ui/button';
import { Loader2, Upload } from 'lucide-react';
import { PlayStatus } from '@/types';
import type { CsvInspectResponse, CsvMapping, CsvPresetInfo } from '@/types';
import { emptyCsvMapping, initStatusValueMap, availableHeaders } from './csv-mapping';

// shadcn Select cannot hold an empty-string value, so "no column" uses a sentinel.
const NONE = '__none__';

// Labels are csvMapping.field.<key> in the sync catalog.
const OPTIONAL_FIELDS = [
  'igdb_id',
  'platform',
  'storefront',
  'rating',
  'notes',
  'acquired_date',
  'hours_played',
  'tags',
  'loved',
] as const;

type OptionalKey = (typeof OPTIONAL_FIELDS)[number];

const RATING_SCALES = [5, 10, 100] as const;

interface CsvMappingDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  inspect: CsvInspectResponse;
  isImporting: boolean;
  onImport: (result: { format: string; mapping: CsvMapping }) => void;
}

// CsvMappingDialog is the Dialog shell. The form body is mounted only while open
// so its local mapping state resets on every reopen (matching the inner-body
// pattern other dialogs in this app use) — otherwise a second CSV upload would
// inherit the previous file's column selections.
export function CsvMappingDialog({
  open,
  onOpenChange,
  inspect,
  isImporting,
  onImport,
}: CsvMappingDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg">
        {open && (
          <CsvMappingForm
            inspect={inspect}
            isImporting={isImporting}
            onImport={onImport}
            onCancel={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

interface CsvMappingFormProps {
  inspect: CsvInspectResponse;
  isImporting: boolean;
  onImport: (result: { format: string; mapping: CsvMapping }) => void;
  onCancel: () => void;
}

function CsvMappingForm({ inspect, isImporting, onImport, onCancel }: CsvMappingFormProps) {
  const { t } = useTranslation('sync');
  const [mapping, setMapping] = useState<CsvMapping>(
    () => inspect.suggested_mapping ?? emptyCsvMapping(),
  );
  const [format, setFormat] = useState(() => inspect.detected?.slug ?? 'generic');
  const isPreset = format !== 'generic';
  const isAutoDetected = format === inspect.detected?.slug;
  // Presets are listed alphabetically by display name; "Generic CSV" stays pinned
  // at the top as the default (manual-mapping) option, not a named source.
  const presets: CsvPresetInfo[] = useMemo(
    () => [...(inspect.presets ?? [])].sort((a, b) => a.name.localeCompare(b.name)),
    [inspect.presets],
  );

  const setColumn = (key: 'title' | OptionalKey, raw: string) => {
    const value = raw === NONE ? '' : raw;
    setMapping((m) => ({ ...m, columns: { ...m.columns, [key]: value } }));
  };

  const handleStatusColumn = (raw: string) => {
    const column = raw === NONE ? '' : raw;
    const distinct = column
      ? (inspect.columns.find((c) => c.name === column)?.distinct_values ?? [])
      : [];
    setMapping((m) => ({ ...m, status: { column, value_map: initStatusValueMap(distinct) } }));
  };

  const statusColumnInfo = useMemo(
    () => inspect.columns.find((c) => c.name === mapping.status.column),
    [inspect.columns, mapping.status.column],
  );

  const columnSelect = (
    id: string,
    label: string,
    value: string,
    onChange: (raw: string) => void,
  ) => (
    <Select value={value || NONE} onValueChange={onChange}>
      <SelectTrigger id={id} aria-label={t('csvMapping.columnAria', { field: label })}>
        <SelectValue placeholder={t('csvMapping.none')} />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={NONE}>{t('csvMapping.none')}</SelectItem>
        {availableHeaders(inspect.headers, mapping, value).map((h) => (
          <SelectItem key={h} value={h}>
            {h}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );

  const titleSelect = columnSelect(
    'csv-title',
    t('csvMapping.field.title'),
    mapping.columns.title,
    (raw) => setColumn('title', raw),
  );
  const statusSelect = columnSelect(
    'csv-status',
    t('csvMapping.field.status'),
    mapping.status.column,
    handleStatusColumn,
  );

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t('csvMapping.title')}</DialogTitle>
        <DialogDescription>
          {t('csvMapping.rowsDetected', { count: inspect.row_count })}
        </DialogDescription>
      </DialogHeader>

      <div className="space-y-5">
        <div className="grid grid-cols-2 items-center gap-2">
          <Label htmlFor="csv-format">{t('csvMapping.preset')}</Label>
          <Select value={format} onValueChange={setFormat}>
            <SelectTrigger id="csv-format" aria-label={t('csvMapping.preset')}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="generic">{t('csvMapping.genericCsv')}</SelectItem>
              {presets.map((p) => (
                <SelectItem key={p.slug} value={p.slug}>
                  {p.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>

        {isPreset && (
          <p className="text-sm text-muted-foreground">
            {t(isAutoDetected ? 'csvMapping.presetDetected' : 'csvMapping.presetMapped', {
              preset: presets.find((p) => p.slug === format)?.name ?? format,
            })}
          </p>
        )}

        {!isPreset && (
          <section className="space-y-3">
            <h4 className="text-sm font-semibold">{t('csvMapping.mapColumns')}</h4>

            <div className="grid grid-cols-2 items-center gap-2">
              <Label htmlFor="csv-title">
                {t('csvMapping.field.title')} <span className="text-destructive">*</span>
              </Label>
              {titleSelect}
            </div>

            <div className="grid grid-cols-2 items-center gap-2">
              <Label htmlFor="csv-status">{t('csvMapping.field.status')}</Label>
              {statusSelect}
            </div>

            {OPTIONAL_FIELDS.map((key) => (
              <div key={key} className="grid grid-cols-2 items-center gap-2">
                <Label htmlFor={`csv-${key}`}>{t(`csvMapping.field.${key}`)}</Label>
                <div className="flex items-center gap-2">
                  {columnSelect(
                    `csv-${key}`,
                    t(`csvMapping.field.${key}`),
                    mapping.columns[key],
                    (raw) => setColumn(key, raw),
                  )}
                  {key === 'rating' && mapping.columns.rating && (
                    <Select
                      value={String(mapping.rating_scale)}
                      onValueChange={(v) => setMapping((m) => ({ ...m, rating_scale: Number(v) }))}
                    >
                      <SelectTrigger aria-label={t('csvMapping.ratingScale')} className="w-28">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {RATING_SCALES.map((max) => (
                          <SelectItem key={max} value={String(max)}>
                            {t('csvMapping.outOf', { max })}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                </div>
              </div>
            ))}

            <div className="flex items-center gap-2 pt-1">
              <Switch
                id="csv-merge"
                checked={mapping.merge_by_title}
                onCheckedChange={(checked) =>
                  setMapping((m) => ({ ...m, merge_by_title: checked }))
                }
              />
              <Label htmlFor="csv-merge">{t('csvMapping.mergeByTitle')}</Label>
            </div>
          </section>
        )}

        {!isPreset &&
          mapping.status.column &&
          (statusColumnInfo?.distinct_values.length ?? 0) > 0 && (
            <section className="space-y-3">
              <h4 className="text-sm font-semibold">{t('csvMapping.mapStatusValues')}</h4>
              {statusColumnInfo?.distinct_truncated && (
                <p className="text-xs text-muted-foreground">
                  {t('csvMapping.truncated', { count: statusColumnInfo.distinct_values.length })}
                </p>
              )}
              {statusColumnInfo?.distinct_values.map((value) => (
                <div key={value} className="grid grid-cols-2 items-center gap-2">
                  <Label htmlFor={`csv-sv-${value}`} className="truncate">
                    {t('csvMapping.quotedValue', { value })}
                  </Label>
                  <Select
                    value={mapping.status.value_map[value] ?? PlayStatus.NOT_STARTED}
                    onValueChange={(v) =>
                      setMapping((m) => ({
                        ...m,
                        status: { ...m.status, value_map: { ...m.status.value_map, [value]: v } },
                      }))
                    }
                  >
                    <SelectTrigger
                      id={`csv-sv-${value}`}
                      aria-label={t('csvMapping.statusFor', { value })}
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <PlayStatusSelectItems />
                    </SelectContent>
                  </Select>
                </div>
              ))}
            </section>
          )}
      </div>

      <DialogFooter>
        <Button variant="outline" onClick={onCancel} disabled={isImporting}>
          {t('cancel', { ns: 'common' })}
        </Button>
        <Button
          onClick={() => onImport({ format, mapping })}
          disabled={(!isPreset && !mapping.columns.title) || isImporting}
        >
          {isImporting ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              {t('csvMapping.importing')}
            </>
          ) : (
            <>
              <Upload className="mr-2 h-4 w-4" />
              {t('csvMapping.importRows', { count: inspect.row_count })}
            </>
          )}
        </Button>
      </DialogFooter>
    </>
  );
}
