'use strict';
let uiLanguage=localStorage.getItem('familiar-language')||'en';
let words={};
function tr(value){
 return uiLanguage==='de'&&typeof value==='string'?(words[value]||words[value.toLowerCase()]||value):value;
}
function initLocale(lang){
 uiLanguage=lang==='de'?'de':'en';
 document.documentElement.lang=uiLanguage;
 localStorage.setItem('familiar-language',uiLanguage);
 return fetch('/de.json').then(r=>r.json()).then(data=>{
  words=data;
  document.querySelectorAll('button,summary,label,legend,option,h1,h2,h3,small,a,.house-overview span,.theme-picker span').forEach(el=>{
   if(el.tagName==='OPTION'&&!el.hasAttribute('value'))el.value=el.textContent.trim();
   for(const n of el.childNodes){
    if(n.nodeType!==3||!n.textContent.trim())continue;
    const base=n.textContent.trim();
    n.textContent=n.textContent.replace(base,tr(base));
   }
  });
 });
}
const localeReady=initLocale(uiLanguage).catch(()=>{});
