import { APIError } from '@/features/auth/api';

// After a 429 nothing is requested automatically for 5 minutes. The API does not say when a limit ends,
// and more requests only use up the budget of the hosting plan.
export const limitedPause=300_000;
export const limited=(error:unknown)=>error instanceof APIError&&error.status===429;
export const paused=(error:unknown,failedAt:number)=>limited(error)&&Date.now()-failedAt<limitedPause;
// The time until the next automatic request. The pause counts from the failure, also when a timer starts later.
export function pauseLeft(error:unknown,failedAt:number,otherwise:number) {
  const left=failedAt+limitedPause-Date.now();
  return limited(error)&&left>0?left:otherwise;
}

type Failure={state:{error:unknown;errorUpdatedAt:number}};
const allowed=({state}:Failure)=>!paused(state.error,state.errorUpdatedAt);

// Panels that mount together or return to focus shortly after a load reuse its data. Changes still refetch through invalidation.
export const queryDefaults={retry:false,staleTime:10_000,refetchOnWindowFocus:allowed,refetchOnReconnect:allowed};
