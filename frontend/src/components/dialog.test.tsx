// @vitest-environment jsdom
import { cleanup,fireEvent,render,screen } from '@testing-library/react';
import { afterEach,beforeEach,expect,it,vi } from 'vitest';
import { Dialog } from './dialog';
import { DiscardGuard,useDiscardGuard } from './discard-guard';

const showModal=vi.fn(function(this:HTMLDialogElement){this.open=true;});
beforeEach(()=>{showModal.mockClear();HTMLDialogElement.prototype.showModal=showModal;HTMLDialogElement.prototype.close=function(){this.open=false;};});
afterEach(cleanup);
const onClose=vi.fn();
beforeEach(()=>onClose.mockClear());

function Form({dirty,busy}:{dirty:boolean;busy?:boolean}) {
  const guard=useDiscardGuard(dirty,onClose);
  return <Dialog title="Form" busy={busy} onDismiss={guard.dismiss}><input aria-label="Field"/><DiscardGuard guard={guard}><button type="button" onClick={guard.dismiss}>Cancel</button><button type="submit">Save</button></DiscardGuard></Dialog>;
}
const dialog=()=>screen.getByRole('dialog');
// Chrome does not let a page cancel a second Escape in a row, so the key itself has to be handled.
const escape=()=>fireEvent.keyDown(screen.getByLabelText('Field'),{key:'Escape'});

it.each([['Escape',escape],['the close button',()=>fireEvent.click(screen.getByRole('button',{name:'Close dialog'}))],['Cancel',()=>fireEvent.click(screen.getByRole('button',{name:'Cancel'}))],['a native cancel',()=>fireEvent(dialog(),new Event('cancel',{cancelable:true}))]])('asks before %s closes a changed form',(_,dismiss)=>{
  render(<Form dirty/>);
  dismiss();
  expect(onClose).not.toHaveBeenCalled();
  expect(screen.getByRole('alert').textContent).toBe('Do you want to discard your unsaved changes?');
  fireEvent.click(screen.getByRole('button',{name:'Continue editing'}));
  expect(screen.queryByRole('alert')).toBeNull();
  dismiss();
  fireEvent.click(screen.getByRole('button',{name:'Discard changes'}));
  expect(onClose).toHaveBeenCalledOnce();
});

it('keeps asking when Escape is pressed again',()=>{
  render(<Form dirty/>);
  expect(escape()).toBe(false);escape();
  expect(onClose).not.toHaveBeenCalled();
  expect(screen.getByRole('button',{name:'Continue editing'})).toBeTruthy();
});

it('returns the focus to the field that had it',()=>{
  render(<Form dirty/>);
  screen.getByLabelText('Field').focus();
  escape();
  expect(document.activeElement).toBe(screen.getByRole('button',{name:'Continue editing'}));
  fireEvent.click(screen.getByRole('button',{name:'Continue editing'}));
  expect(document.activeElement).toBe(screen.getByLabelText('Field'));
});

it('closes an unchanged form at once, but not while it is busy or while text is composed',()=>{
  const {rerender}=render(<Form dirty={false} busy/>);
  escape();
  expect(onClose).not.toHaveBeenCalled();
  rerender(<Form dirty={false}/>);
  fireEvent.keyDown(screen.getByLabelText('Field'),{key:'Escape',isComposing:true});
  expect(onClose).not.toHaveBeenCalled();
  escape();
  expect(onClose).toHaveBeenCalledOnce();
});

it('leaves the outer dialog open when Escape closes a nested one',()=>{
  const inner=vi.fn();
  render(<Dialog title="Outer" onDismiss={onClose}><Dialog title="Inner" onDismiss={inner}><input aria-label="Field"/></Dialog></Dialog>);
  escape();
  expect(inner).toHaveBeenCalledOnce();
  expect(onClose).not.toHaveBeenCalled();
});

it('reopens when the browser closes the dialog on its own',()=>{
  render(<Form dirty/>);
  const element=dialog() as HTMLDialogElement;
  element.open=false;fireEvent(element,new Event('close'));
  expect(showModal).toHaveBeenCalledTimes(2);
});
