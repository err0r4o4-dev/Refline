import { useEffect,useState } from 'react';

const inputs=['pointermove','pointerdown','keydown','touchstart','scroll'] as const;

// False after a time without input, so repeated requests can stop while nobody uses the page.
export function useActive(idleAfter=300_000):boolean {
  const [active,setActive]=useState(true);
  useEffect(()=>{
    let timer:ReturnType<typeof setTimeout>|undefined;
    function start(){timer=setTimeout(()=>{timer=undefined;setActive(false);},idleAfter);}
    // Input is frequent, so it sets the state only when it ends the idle time.
    function restart(){if(timer===undefined)setActive(true);clearTimeout(timer);start();}
    const options={passive:true,capture:true};
    start();
    for(const type of inputs)window.addEventListener(type,restart,options);
    return ()=>{clearTimeout(timer);for(const type of inputs)window.removeEventListener(type,restart,options);};
  },[idleAfter]);
  return active;
}
