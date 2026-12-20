'use client';

import { useT } from '@/lib/i18n/provider';

export function LoadMore({query}:{query:{hasNextPage:boolean;isFetchingNextPage:boolean;fetchNextPage:()=>unknown}}) {
  const t=useT();
  if (!query.hasNextPage) return null;
  return <button type="button" className="secondary-button load-more" disabled={query.isFetchingNextPage} onClick={()=>query.fetchNextPage()}>{query.isFetchingNextPage?t('common.loading'):t('common.loadMore')}</button>;
}
