import { readFileSync } from 'node:fs';
import { describe,expect,it } from 'vitest';

type Tokens=Record<string,string>;
const css=readFileSync(new URL('./globals.css',import.meta.url),'utf8');

// The custom properties of the first block that starts with this selector.
function block(selector:string,from=0):Tokens {
  const start=css.indexOf(selector+' {',from);
  if(start<0)throw Error(`No block for ${selector}`);
  const body=css.slice(css.indexOf('{',start)+1,css.indexOf('}',start));
  return Object.fromEntries([...body.matchAll(/--([\w-]+):\s*([^;]+);/g)].map(match=>[match[1],match[2].trim()]));
}
const light=block(':root');
const systemDark=block(":root:not([data-theme='light'])",css.indexOf('@media (prefers-color-scheme: dark)'));
const chosenDark=block("\n:root[data-theme='dark']");
const themes:[string,Tokens][]=[['light',light],['dark',{...light,...chosenDark}]];

// WCAG 2 contrast ratio of two hex colours.
function luminance(hex:string){
  const digits=hex.slice(1),full=digits.length===3?[...digits].map(digit=>digit+digit).join(''):digits;
  if(!/^[\da-f]{6}$/i.test(full))throw Error(`Not a hex colour: ${hex}`);
  const [red,green,blue]=[0,2,4].map(at=>parseInt(full.slice(at,at+2),16)/255).map(part=>part<=.04045?part/12.92:((part+.055)/1.055)**2.4);
  return .2126*red+.7152*green+.0722*blue;
}
function contrast(one:string,other:string){
  const [low,high]=[luminance(one),luminance(other)].sort((a,b)=>a-b);
  return (high+.05)/(low+.05);
}

describe('design tokens',()=>{
  it('defines the surfaces, the shadows and the base line in every theme',()=>{
    for(const [name,tokens] of themes)for(const token of ['ground','raise','lift','float','main-line'])
      expect(tokens[token],`--${token} in ${name}`).toBeTruthy();
    for(const token of ['ground','raise','lift','float','main-line'])expect(chosenDark[token],`--${token} for dark`).toBeTruthy();
  });
  it('has the same values in both dark blocks',()=>expect(systemDark).toEqual(chosenDark));
  it.each(themes)('keeps text readable in %s',(_,tokens)=>{
    for(const ink of ['text','text-muted','accent-text','todo','in-progress','merged','done','danger','warning'])
      for(const ground of ['ground','canvas','surface','raise','surface-muted'])
        expect(contrast(tokens[ink],tokens[ground]),`${ink} on ${ground}`).toBeGreaterThanOrEqual(4.5);
  });
  it.each(themes)('keeps lines and controls visible in %s',(_,tokens)=>{
    for(const line of ['main-line','control-border'])for(const ground of ['canvas','surface','raise'])
      expect(contrast(tokens[line],tokens[ground]),`${line} on ${ground}`).toBeGreaterThanOrEqual(3);
  });
});
