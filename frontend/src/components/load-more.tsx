export function LoadMore({query}:{query:{hasNextPage:boolean;isFetchingNextPage:boolean;fetchNextPage:()=>unknown}}) {
  if (!query.hasNextPage) return null;
  return <button type="button" className="secondary-button load-more" disabled={query.isFetchingNextPage} onClick={()=>query.fetchNextPage()}>{query.isFetchingNextPage?'Loading…':'Load more'}</button>;
}
