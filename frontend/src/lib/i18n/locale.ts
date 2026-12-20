import { en,type MessageKey } from './messages/en';
import { th } from './messages/th';

export const locales=['en','th'] as const;
export type Locale=(typeof locales)[number];
export const defaultLocale:Locale='en';
export const localeCookie='refline-locale';
export const htmlLang:Record<Locale,string>={en:'en',th:'th'};

const dictionaries:Record<Locale,Record<MessageKey,string>>={en,th};

export function parseLocale(value:string|undefined|null):Locale {
  return locales.find(locale=>locale===value)??defaultLocale;
}

// Dates use the Gregorian calendar in Thai too, so they match the dates the API and GitHub show.
export const intlLocale:Record<Locale,string>={en:'en',th:'th-u-ca-gregory'};

export type Params=Record<string,string|number>;
export type Translate=(key:MessageKey,params?:Params)=>string;

export function translate(locale:Locale,key:MessageKey,params?:Params):string {
  const text=dictionaries[locale][key];
  return params?text.replace(/\{(\w+)\}/g,(match,name:string)=>name in params?String(params[name]):match):text;
}

export function isMessageKey(value:string):value is MessageKey { return Object.hasOwn(en,value); }

// Validation and thrown errors carry a message key so they can be shown in the current language.
// The generic API fallback text is mapped too, because the API client has no access to the language.
export function msg(t:Translate,message?:string|null):string {
  if(!message)return '';
  if(message===en['error.generic'])return t('error.generic');
  return isMessageKey(message)?t(message):message;
}

export function translator(locale:Locale):Translate {
  return (key,params)=>translate(locale,key,params);
}
