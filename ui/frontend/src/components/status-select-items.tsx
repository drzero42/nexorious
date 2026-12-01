import { useStatusLabels } from '@/hooks/use-status-labels';
import { SelectItem } from '@/components/ui/select';
import { OWNERSHIP_STATUSES, PLAY_STATUSES } from '@/lib/play-status';

/** One `SelectItem` per play status, in display order, for a status `Select`. */
export function PlayStatusSelectItems() {
  const { playStatusLabel } = useStatusLabels();
  return PLAY_STATUSES.map((status) => (
    <SelectItem key={status} value={status}>
      {playStatusLabel(status)}
    </SelectItem>
  ));
}

/** One `SelectItem` per ownership status, in display order, for a status `Select`. */
export function OwnershipStatusSelectItems() {
  const { ownershipStatusLabel } = useStatusLabels();
  return OWNERSHIP_STATUSES.map((status) => (
    <SelectItem key={status} value={status}>
      {ownershipStatusLabel(status)}
    </SelectItem>
  ));
}
