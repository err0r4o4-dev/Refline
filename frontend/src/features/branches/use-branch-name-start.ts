import { useQuery } from '@tanstack/react-query';
import type { components } from '@/lib/api-types';
import { api } from '../auth/api';

// The start of the next branch name, or undefined while it is unknown. Another branch changes it, so each dialog asks again.
export function useBranchNameStart(userId:string,taskId:string):string|undefined {
  return useQuery({queryKey:['branch-name',userId,taskId],queryFn:()=>api<components['schemas']['BranchNameStart']>(`tasks/${taskId}/branch-name`),gcTime:0,staleTime:Infinity,retry:false}).data?.prefix;
}
