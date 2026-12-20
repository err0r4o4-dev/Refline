import { useInfiniteQuery } from '@tanstack/react-query';
import { api } from '@/features/auth/api';

type Page<T>={items:T[];next_cursor:string|null;incomplete?:boolean};

// A page can be short or empty while more results exist, so only the cursor decides whether to offer more.
export function usePages<T>(queryKey:readonly unknown[],path:string,enabled=true) {
  const query=useInfiniteQuery({queryKey,enabled,initialPageParam:'',
    queryFn:({pageParam})=>api<Page<T>>(pageParam?`${path}${path.includes('?')?'&':'?'}cursor=${encodeURIComponent(pageParam)}`:path),
    getNextPageParam:last=>last.next_cursor??undefined});
  return {...query,items:query.data?.pages.flatMap(page=>page.items)??[],incomplete:query.data?.pages.some(page=>page.incomplete)??false};
}
