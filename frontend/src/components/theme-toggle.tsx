'use client';

import { useTheme } from 'next-themes';
import { useT } from '@/lib/i18n/provider';
import { Icon } from './icon';

// The sun shows while dark and the moon while light, chosen by CSS so it matches before hydration.
// Read the resolved theme from the same attribute that controls the page colors.
// Busy uses aria-disabled, not disabled: a natively disabled button drops focus, which closes the menu holding it.
export function ThemeToggle({disabled=false,onChange}:{disabled?:boolean;onChange:(theme:'light'|'dark')=>void}) {
  const t=useT();
  function toggle() {
    if(disabled)return;
    const root=document.documentElement;
    const current=root.dataset.theme;
    const dark=current==='dark'||(current!=='light'&&window.matchMedia?.('(prefers-color-scheme: dark)').matches);
    onChange(dark?'light':'dark');
  }
  return <button type="button" className="icon-button" title={t('theme.switch')} aria-disabled={disabled} onClick={toggle}><span className="theme-sun"><Icon name="sun"/></span><span className="theme-moon"><Icon name="moon"/></span><span className="sr-only">{t('theme.switch')}</span></button>;
}

// For pages without a signed-in profile. The profile preference replaces this choice after sign-in.
export function LocalThemeToggle() {
  const {setTheme}=useTheme();
  return <ThemeToggle onChange={setTheme}/>;
}
