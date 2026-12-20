import { useEffect,useState } from 'react';

// Delays a value that triggers a remote request, so typing does not send one request per key.
export function useDebounced<T>(value:T,delay=350):T {
  const [settled,setSettled]=useState(value);
  useEffect(()=>{const timer=setTimeout(()=>setSettled(value),delay);return ()=>clearTimeout(timer);},[value,delay]);
  return settled;
}
