import { useInfiniteQuery } from '@tanstack/react-query';
import { api,APIError } from '@/features/auth/api';
import { limited,limitedPause,paused } from './rate-limit';

type Page<T>={items:T[];next_cursor:string|null;incomplete?:boolean};

// Repeating a list requests every loaded page, and after a 401 only a new sign-in helps.
// A list that never loaded would show its loading state each time.
const repeatable=(pages:number|undefined,error:unknown)=>pages===1&&!(error instanceof APIError&&error.status===401);

// A page can be short or empty while more results exist, so only the cursor decides whether to offer more.
export function usePages<T>(queryKey:readonly unknown[],path:string,enabled=true,refresh:number|false=false) {
  const query=useInfiniteQuery({queryKey,enabled,initialPageParam:'',
    queryFn:({pageParam})=>api<Page<T>>(pageParam?`${path}${path.includes('?')?'&':'?'}cursor=${encodeURIComponent(pageParam)}`:path),
    getNextPageParam:last=>last.next_cursor??undefined,
    refetchInterval:({state})=>repeatable(state.data?.pages.length,state.error)&&(refresh&&limited(state.error)?limitedPause:refresh)});
  return {...query,items:query.data?.pages.flatMap(page=>page.items)??[],incomplete:query.data?.pages.some(page=>page.incomplete)??false,repeatable:repeatable(query.data?.pages.length,query.error),paused:()=>paused(query.error,query.errorUpdatedAt)};
}
