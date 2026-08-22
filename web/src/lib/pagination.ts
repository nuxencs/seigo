export type PagePagination = { offset: number; limit: number; total: number };

export function paginationRangeLabel(pagination: PagePagination) {
  if (pagination.total === 0) return "0 results";
  return `${pagination.offset + 1}-${Math.min(pagination.offset + pagination.limit, pagination.total)} of ${pagination.total}`;
}
