'use client';

import { useTheme } from 'next-themes';
import { Icon } from './icon';

// The sun shows while dark and the moon while light, chosen by CSS so it matches before hydration.
// The rendered scheme is read on click, because the server cannot know what System resolves to.
export function ThemeToggle({disabled=false,onChange}:{disabled?:boolean;onChange:(theme:'light'|'dark')=>void}) {
  return <button type="button" className="icon-button" title="Switch between light and dark" disabled={disabled} onClick={()=>onChange(getComputedStyle(document.documentElement).colorScheme==='dark'?'light':'dark')}><span className="theme-sun"><Icon name="sun"/></span><span className="theme-moon"><Icon name="moon"/></span><span className="sr-only">Switch between light and dark</span></button>;
}

// For pages without a signed-in profile. The profile preference replaces this choice after sign-in.
export function LocalThemeToggle() {
  const {setTheme}=useTheme();
  return <ThemeToggle onChange={setTheme}/>;
}
