package api

import (
	"errors"
	"strconv"
)

// pageNumber defaults invalid pages to one. Positive values beyond the
// integer range saturate, so they still select a page past the end.
func pageNumber(param string) int {
	page, err := strconv.Atoi(param)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 1
	}
	return max(page, 1)
}

// pageOffset multiplies only when the requested page is within the result
// set, so a huge page number cannot wrap around to an earlier page.
func pageOffset(page, pageSize int, total int64) (int64, bool) {
	index := int64(page - 1)
	size := int64(pageSize)
	if total <= 0 || index > (total-1)/size {
		return 0, false
	}
	return index * size, true
}

// pageSize is the per_page query value, clamped to maxSize. A missing,
// non-numeric or below-1 value gets def. Values beyond the integer range
// saturate, so a huge one clamps to maxSize too.
func pageSize(param string, def, maxSize int) int {
	size, err := strconv.Atoi(param)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return def
	}
	if size < 1 {
		return def
	}
	return min(size, maxSize)
}
