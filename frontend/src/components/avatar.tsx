import Image from 'next/image';
import { useState } from 'react';
import { useT } from '@/lib/i18n/provider';

const tones=5;

function initials(name:string) {
  const words=name.split(/[^\p{L}\p{N}]+/u).filter(Boolean);
  return (words.length>1?`${words[0][0]}${words[1][0]}`:(words[0]??'?').slice(0,2)).toUpperCase();
}

export function tone(id:string) {
  let sum=0;
  for(const character of id)sum=(sum*31+character.charCodeAt(0))%9973;
  return sum%tones;
}

export type Person={id:string;name:string;imageUrl?:string|null};

// decorative hides the avatar when the surrounding control already carries the name.
export function Avatar({id,name,imageUrl,decorative=false}:Person&{decorative?:boolean}) {
  const [failedUrl,setFailedUrl]=useState<string|null>(null);
  const picture=imageUrl&&imageUrl!==failedUrl?imageUrl:null;
  return <span className="avatar" data-tone={tone(id)} {...(decorative?{'aria-hidden':true}:{role:'img','aria-label':name,title:name})}>
    {picture?<Image src={picture} alt="" width={28} height={28} unoptimized referrerPolicy="no-referrer" onError={()=>setFailedUrl(picture)}/>:initials(name)}
  </span>;
}

export function AvatarGroup({people,max=4,label}:{people:Person[];max?:number;label:string}) {
  const t=useT();
  const rest=people.length-max;
  return <span className="avatar-group" role="group" aria-label={label}>
    {people.slice(0,max).map(person=><Avatar key={person.id} {...person}/>)}
    {rest>0&&<span className="avatar" role="img" aria-label={t('common.more',{count:rest})}>+{rest}</span>}
  </span>;
}
