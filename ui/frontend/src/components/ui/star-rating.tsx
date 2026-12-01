import * as React from 'react';
import { useTranslation } from 'react-i18next';
import { cn } from '@/lib/utils';
import { Star } from 'lucide-react';

export interface StarRatingProps {
  value?: number | null;
  onChange?: (value: number | null) => void;
  readonly?: boolean;
  disabled?: boolean;
  size?: 'sm' | 'md' | 'lg';
  clearable?: boolean;
  showLabel?: boolean;
  className?: string;
  id?: string;
}

const sizeConfig = {
  sm: { star: 'w-4 h-4', gap: 'gap-0.5', text: 'text-xs' },
  md: { star: 'w-5 h-5', gap: 'gap-1', text: 'text-sm' },
  lg: { star: 'w-6 h-6', gap: 'gap-1.5', text: 'text-base' },
};

export function StarRating({
  value,
  onChange,
  readonly = false,
  disabled = false,
  size = 'md',
  clearable = true,
  showLabel = false,
  className,
  id,
}: StarRatingProps) {
  const { t } = useTranslation('shell');
  const [hoveredStar, setHoveredStar] = React.useState<number | null>(null);
  const [focusedIndex, setFocusedIndex] = React.useState<number | null>(null);

  const isInteractive = !readonly && !disabled;
  const currentRating = hoveredStar !== null ? hoveredStar : (value ?? null);
  const stars = [1, 2, 3, 4, 5];
  const config = sizeConfig[size];

  const handleClick = (starValue: number) => {
    if (!isInteractive || !onChange) return;

    // If clearable and clicking on the same star, clear the rating. Drop the
    // pointer hover too, so the empty state shows immediately instead of the
    // just-clicked star lingering filled until the pointer leaves (see #845).
    if (clearable && value === starValue) {
      setHoveredStar(null);
      onChange(null);
      return;
    }

    onChange(starValue);
  };

  const handleKeyDown = (event: React.KeyboardEvent) => {
    if (!isInteractive || !onChange) return;

    const currentIndex = focusedIndex ?? (value ?? 1) - 1;

    switch (event.key) {
      case 'ArrowLeft':
      case 'ArrowDown':
        event.preventDefault();
        setFocusedIndex(Math.max(0, currentIndex - 1));
        setHoveredStar(Math.max(1, currentIndex));
        break;
      case 'ArrowRight':
      case 'ArrowUp':
        event.preventDefault();
        setFocusedIndex(Math.min(4, currentIndex + 1));
        setHoveredStar(Math.min(5, currentIndex + 2));
        break;
      case 'Enter':
      case ' ':
        event.preventDefault();
        if (focusedIndex !== null) {
          handleClick(focusedIndex + 1);
        }
        break;
      case 'Escape':
        event.preventDefault();
        setHoveredStar(null);
        setFocusedIndex(null);
        break;
      case '0':
        event.preventDefault();
        if (clearable) {
          onChange(null);
        }
        break;
      case '1':
      case '2':
      case '3':
      case '4':
      case '5':
        event.preventDefault();
        onChange(parseInt(event.key));
        break;
    }
  };

  const handleFocus = () => {
    if (!isInteractive) return;
    if (focusedIndex === null) {
      setFocusedIndex(value ? value - 1 : 0);
      // Only seed the preview fill for keyboard focus. When focus arrives via a
      // mouse click, `hoveredStar` is already set by the star's `mouseEnter` and
      // must win — otherwise the stale `value` would clobber the just-clicked
      // star until the pointer leaves (see #845).
      if (hoveredStar === null) {
        setHoveredStar(value ?? 1);
      }
    }
  };

  const handleBlur = () => {
    setHoveredStar(null);
    setFocusedIndex(null);
  };

  const getAriaLabel = () => {
    if (readonly) {
      return value ? t('starRating.rated', { value }) : t('starRating.notRated');
    }
    const current = value ? String(value) : t('starRating.none');
    return clearable
      ? t('starRating.instructionsClearable', { current })
      : t('starRating.instructions', { current });
  };

  return (
    <div className={cn('inline-flex items-center', config.gap, className)}>
      <div
        id={id}
        role={isInteractive ? 'radiogroup' : 'img'}
        aria-label={getAriaLabel()}
        tabIndex={isInteractive ? 0 : undefined}
        onKeyDown={handleKeyDown}
        onFocus={handleFocus}
        onBlur={handleBlur}
        onMouseLeave={() => isInteractive && setHoveredStar(null)}
        className={cn(
          'inline-flex items-center',
          config.gap,
          isInteractive &&
            'focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2 rounded-sm',
        )}
      >
        {stars.map((star) => {
          const isFilled = currentRating !== null && star <= currentRating;
          const isHovered = hoveredStar !== null && star <= hoveredStar;

          return (
            <button
              key={star}
              type="button"
              disabled={!isInteractive}
              tabIndex={-1}
              onClick={() => handleClick(star)}
              onMouseEnter={() => isInteractive && setHoveredStar(star)}
              aria-label={isInteractive ? t('starRating.star', { count: star }) : undefined}
              aria-pressed={!readonly ? value === star : undefined}
              className={cn(
                'transition-all duration-150 ease-in-out',
                config.star,
                isInteractive && 'cursor-pointer hover:scale-110',
                !isInteractive && 'cursor-default',
              )}
            >
              <Star
                className={cn(
                  'w-full h-full transition-colors',
                  isFilled || isHovered
                    ? 'fill-yellow-400 text-yellow-400'
                    : 'fill-transparent text-muted-foreground/40',
                  isInteractive && !isFilled && !isHovered && 'hover:text-yellow-300',
                  disabled && 'opacity-50',
                )}
              />
            </button>
          );
        })}
      </div>

      {showLabel && (
        <span className={cn('text-muted-foreground ml-2', config.text)}>
          {value !== null ? t('starRating.short', { value }) : t('starRating.notRated')}
        </span>
      )}
    </div>
  );
}
