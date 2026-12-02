'use strict';
let uiLanguage=localStorage.getItem('familiar-language')||'en';
let words={};
function tr(value){
 return uiLanguage==='de'&&typeof value==='string'?(words[value]||words[value.toLowerCase()]||value):value;
}
const staticText=[];
document.querySelectorAll('button,summary,label,legend,option,h1,h2,h3,small,a,p:not([id]),.house-overview span,.theme-picker span').forEach(el=>{
 if(el.tagName==='OPTION'&&!el.hasAttribute('value'))el.value=el.textContent.trim();
 for(const n of el.childNodes){
  if(n.nodeType!==3||!n.textContent.trim())continue;
  const source=n.textContent;
  staticText.push(()=>{if(n.isConnected)n.textContent=source.replace(source.trim(),()=>tr(source.trim()))});
 }
});
document.querySelectorAll('[aria-label],[placeholder],[title],img[alt]').forEach(el=>{
 for(const attr of ['aria-label','placeholder','title','alt']){
  const value=el.getAttribute(attr);if(value)staticText.push(()=>el.setAttribute(attr,tr(value)));
 }
});
let dictionary;
async function initLocale(lang){
 uiLanguage=lang==='de'?'de':'en';
 document.documentElement.lang=uiLanguage;
 localStorage.setItem('familiar-language',uiLanguage);
 if(uiLanguage==='de'&&!Object.keys(words).length){
  dictionary??=fetch('/de.json').then(r=>r.json()).catch(()=>{dictionary=null;return {}});
  words=await dictionary;
 }
 for(const translate of staticText)translate();
 dispatchEvent(new Event('familiar-language'));
}
const localeReady=initLocale(uiLanguage).catch(()=>{});
