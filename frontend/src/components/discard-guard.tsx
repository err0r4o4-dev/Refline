'use client';

import { useRef,useState,type ReactNode } from 'react';
import { useT } from '@/lib/i18n/provider';

type Guard={asking:boolean;dismiss:()=>void;keep:()=>void;discard:()=>void};

// Asks before a form with unsaved changes is closed. Pass dismiss to every control that closes the form.
export function useDiscardGuard(dirty:boolean,onClose:()=>void):Guard {
  const [asking,setAsking]=useState(false);
  const focused=useRef<Element|null>(null);
  return {
    asking,
    dismiss(){if(!dirty)onClose();else if(!asking){focused.current=document.activeElement;setAsking(true);}},
    keep(){setAsking(false);if(focused.current instanceof HTMLElement)focused.current.focus();},
    discard(){setAsking(false);onClose();},
  };
}

// Shows the form's own actions, or the question in their place.
export function DiscardGuard({guard,children}:{guard:Guard;children:ReactNode}) {
  const t=useT();
  // The keys keep React from reusing the form's buttons, which would skip autoFocus and the entrance.
  if(!guard.asking)return <div key="actions" className="dialog-actions">{children}</div>;
  return <div key="question" className="dialog-actions discard-guard" role="group" aria-label={t('discard.question')}>
    <p role="alert">{t('discard.question')}</p>
    <button type="button" className="secondary-button" autoFocus onClick={guard.keep}>{t('discard.keepEditing')}</button>
    <button type="button" className="danger-button" onClick={guard.discard}>{t('discard.confirm')}</button>
  </div>;
}
