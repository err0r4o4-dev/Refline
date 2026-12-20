import { Icon } from './icon';

export function SearchField({label,value,onChange,maxLength=160}:{label:string;value:string;onChange:(value:string)=>void;maxLength?:number}) {
  return <div className="search-box panel-search"><Icon name="search"/><input type="search" aria-label={label} placeholder={label} value={value} maxLength={maxLength} onChange={event=>onChange(event.target.value)}/></div>;
}
