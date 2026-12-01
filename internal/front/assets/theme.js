'use strict';
const themeMedia=matchMedia('(prefers-color-scheme: dark)');
const themeKey='familiar-theme';
const themeValues=['system','light','dark'];
function loadTheme(){
 let preference='system';
 try{preference=localStorage.getItem(themeKey)||'system'}catch{}
 return themeValues.includes(preference)?preference:'system';
}
function applyTheme(){
 const theme=loadTheme();
 document.documentElement.dataset.theme=theme==='system'?(themeMedia.matches?'dark':'light'):theme;
 const picker=document.getElementById('theme-choice');
 if(picker)picker.value=theme;
 dispatchEvent(new Event('familiar-theme'));
}
applyTheme();
themeMedia.addEventListener('change',applyTheme);
addEventListener('storage',e=>{if(e.key===themeKey||e.key===null)applyTheme()});
addEventListener('DOMContentLoaded',()=>{
 const picker=document.getElementById('theme-choice');
 picker?.addEventListener('change',()=>{
  localStorage.setItem(themeKey,picker.value);
  applyTheme();
 });
 applyTheme();
});
