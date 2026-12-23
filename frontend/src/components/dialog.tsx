'use client';

import { useLayoutEffect,useRef,type ReactNode } from 'react';
import { useT } from '@/lib/i18n/provider';
import { Icon } from './icon';
import { RequestError } from './request-error';
import { DialogToaster } from './toast';

// Mount to open and unmount to close. The browser keeps focus inside and returns it to the opener,
// but only if close() runs while the dialog is still in the document, so this needs a layout effect.
// The close button is last, so opening a dialog focuses its first field or safest action.
export function Dialog({title,busy=false,closable=true,onDismiss,children,className}:{title:string;busy?:boolean;closable?:boolean;onDismiss:()=>void;children:ReactNode;className?:string}) {
  const t=useT();
  const dialog=useRef<HTMLDialogElement>(null);
  useLayoutEffect(()=>{const element=dialog.current;element?.showModal();return ()=>element?.close();},[]);
  return <dialog ref={dialog} className={`workspace-dialog${className?` ${className}`:''}`} aria-label={title} onCancel={event=>{event.preventDefault();if(!busy)onDismiss();}}>
    <h2>{title}</h2>
    {children}
    {closable&&<button type="button" className="icon-button dialog-close" disabled={busy} onClick={onDismiss}><Icon name="close"/><span className="sr-only">{t('common.closeDialog')}</span></button>}
    <DialogToaster/>
  </dialog>;
}

export function ConfirmDialog({title,message,action,busy,error,onConfirm,onDismiss}:{title:string;message:string;action:string;busy:boolean;error?:Error|null;onConfirm:()=>void;onDismiss:()=>void}) {
  const t=useT();
  return <Dialog title={title} busy={busy} onDismiss={onDismiss}>
    <p>{message}</p>
    <RequestError error={error}/>
    <div className="dialog-actions">
      <button type="button" className="secondary-button" disabled={busy} autoFocus onClick={onDismiss}>{t('common.cancel')}</button>
      <button type="button" className="danger-button" disabled={busy} onClick={onConfirm}>{busy?t('common.working'):action}</button>
    </div>
  </Dialog>;
}
