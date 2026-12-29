'use strict';
let currentReply,mindOwner;
const selectors={Species:'species',Language:'speechlang',Inference:'modes',Model:'personalmodel',Speech:'speechmode',Verbosity:'speechlength',History:'savehistory',SpeechInterval:'speechinterval'};
function loadMind(f){
 let s={};
 try{s=JSON.parse(f.Preferences?.['digital-familiar/mind/1']?.[0]||'{}')}catch{}
 const options={Species:'wolf',Language:'en',Inference:'inherit',Model:'',Speech:'always',Verbosity:'brief',History:false,SpeechInterval:0,...s};
 if(focus!==mindOwner||!$('mindpanel').contains(document.activeElement)&&!$('mindpanel').dataset.edited){
  mindOwner=focus;delete $('mindpanel').dataset.edited;
  for(const [key,id] of Object.entries(selectors)){
   if(key==='History')$(id).checked=options[key];else $(id).value=options[key];
  }
 }
 $('recentconversation').replaceChildren(...(options.Recent||[]).map(r=>node('li',(r.Role==='owner'?tr('You'):r.Role==='familiar'?f.Name:r.Role)+': '+r.Text)));
 $('keepconversation').hidden=!options.History;
}
for(const id of Object.values(selectors))if(id!=='species')$(id).addEventListener('input',()=>{$('mindpanel').dataset.edited='yes'});
// A new species applies at once, like the graphics choices. Other unsaved
// fields keep waiting for the button.
$('species').addEventListener('change',async()=>{
 const ID=focus,Species=$('species').value;
 try{
  let s={};
  try{s=JSON.parse((await call('get',{ID})).Preferences?.['digital-familiar/mind/1']?.[0]||'{}')}catch{}
  const settings={Species:'wolf',Language:'en',Inference:'inherit',Model:'',Speech:'always',Verbosity:'brief',History:false,SpeechInterval:0,...s,Species};
  delete settings.Recent;
  await call('mind-configure',{ID,Text:JSON.stringify(settings)});
  $('notice').textContent=tr('Appearance saved.');await refresh();
 }catch(e){$('notice').textContent=tr(e.message);}
});
wire('savemind',async()=>{
 const settings={};
 for(const [key,id] of Object.entries(selectors))settings[key]=key==='History'?$(id).checked:key==='SpeechInterval'?Number($(id).value):$(id).value;
 await call('mind-configure',{ID:focus,Text:JSON.stringify(settings)});
 delete $('mindpanel').dataset.edited;
 await refresh();
});
wire('talk',async()=>{
 const ID=focus,Text=$('message').value;
 $('speech').textContent=tr('Waiting for reply…');
 let r;
 try{r=await call('chat-start',{ID,Text})}catch(e){
  if(!e.message.includes('unknown resident action'))throw e;
  const prev=await call('chat',{ID,Text});$('speech').textContent=prev.Text;return;
 }
 currentReply={ID,Other:r.ID};
 $('cancelreply').hidden=false;
 try{
  while(r.Status==='pending'){
   await new Promise(resolve=>setTimeout(resolve,360));
   r=await call('chat-poll',currentReply);
  }
  $('speech').textContent=r.Status==='complete'?r.Answer.Text:tr('Reply cancelled.');
  if(r.Status==='complete')loadMind(await call('get',{ID}));
 }finally{currentReply=null;$('cancelreply').hidden=true}
});
wire('cancelreply',async()=>{if(currentReply)await call('chat-cancel',currentReply)});
$('interface-language').value=uiLanguage;
$('interface-language').onchange=()=>{$('interface-language').dataset.edited='yes'};
wire('uilanguage',async()=>{
 const Value=$('interface-language').value;
 await call('interface-language',{Value});
 delete $('interface-language').dataset.edited;
 await initLocale(Value);await refresh();$('appearance-feedback').textContent=tr('Interface language saved.');
});
const models={LanguageCorrection:'model-language-correction',Engine:'engine',URL:'modelurl',Model:'hostmodel',Background:'modelbackground',Provide:'modelpeer',SharePrivateContext:'modelprivate',Workers:'modelworkers',MinimumRAMMiB:'modelram',ContextBytes:'modelcontext',ReplyTokens:'modelreply',TimeoutSeconds:'modeltimeout'};
let savedProviderEngine='',savedProviderURL='';
const providerDefaults={'ollama':'http://127.0.0.1:11434','llama.cpp':'http://127.0.0.1:8080','lm-studio':'http://127.0.0.1:1234'};
$('engine').addEventListener('change',()=>{
 const url=$('modelurl');
 if(!url.value||Object.values(providerDefaults).includes(url.value))url.value=providerDefaults[$('engine').value]||'';
 $('providerpanel').dataset.edited='yes';
});
$('providerpanel').addEventListener('input',e=>{if(e.target.matches('input,select'))$('providerpanel').dataset.edited='yes';});
const flags=new Set(['Provide','SharePrivateContext','Background','LanguageCorrection']), numeric=new Set(['Workers','MinimumRAMMiB','ContextBytes','ReplyTokens','TimeoutSeconds']);
async function loadProvider(){
 const cfg=await call('config');
 if($('providerpanel').dataset.edited)return;
 savedProviderEngine=cfg.Model.Engine;savedProviderURL=cfg.Model.URL;
 for(const [key,id] of Object.entries(models)){
  if(flags.has(key))$(id).checked=!!cfg.Model[key];else $(id).value=cfg.Model[key]??0;
 }
 if(!$('interface-language').dataset.edited)$('interface-language').value=cfg.Language||'en';
}
$('providerpanel').ontoggle=()=>{if($('providerpanel').open)loadProvider().catch(e=>$('inferenceoutput').textContent=tr(e.message))};
wire('modelsave',async()=>{
 const cfg=await call('config');
 for(const [key,id] of Object.entries(models))cfg.Model[key]=flags.has(key)?$(id).checked:numeric.has(key)?Number($(id).value):$(id).value.trim();
 await call('configure',{Settings:cfg});delete $('providerpanel').dataset.edited;savedProviderEngine=cfg.Model.Engine;savedProviderURL=cfg.Model.URL;$('inferenceoutput').textContent=tr('Settings saved.');
});
wire('modeltest',async()=>{
 if($('providerpanel').dataset.edited)throw Error('Save inference settings before testing.');
 const a=await call('inference-test');$('inferenceoutput').textContent=a.Text+' · '+a.TokensPerSecond.toFixed(1)+' tok/s · '+tr('Tier')+' '+a.Tier;
});
wire('modellist',async()=>{
 if($('engine').value!==savedProviderEngine||$('modelurl').value!==savedProviderURL)throw Error('Save the provider and endpoint before listing models.');
 const values=await call('inference-models');
 for(const id of ['modelchoices','personalchoices'])$(id).replaceChildren(...values.map(v=>{const n=document.createElement('option');n.value=v;return n}));
 $('inferenceoutput').textContent=tr('Available models')+' · '+values.length;
});
wire('conversation',async()=>{
 const partner=$('other').value;
 if(partner.startsWith('guest-')){
  $('speech').textContent=tr(await call('interact',{ID:focus,Value:'talk',Other:partner}));
  return;
 }
 const lines=await call('world',{ID:focus,Value:'conversation',Other:partner});
 $('speech').textContent=lines.map(r=>r.Role+': '+r.Text).join('\n');
});

async function renderInference(){
 const v=await call('inference-diagnostics',{ID:focus});
 $('diagnostic-output').textContent=[
  tr('Provider')+' · '+(v.Provider||tr('Offline')),
  tr('Model')+' · '+v.Model,
  tr('Speech language')+' · '+v.Language,
  tr('Route')+' · '+tr(v.Route),
  tr('Current mode')+' · '+tr(v.Mode),
  tr('Generation latency')+' · '+v.LatencyMS+' ms',
  tr('Last successful generation')+' · '+(v.LastSuccess.startsWith('0001')?'–':new Date(v.LastSuccess).toLocaleString()),
  tr('Last generation failure')+' · '+tr(v.LastFailure||'–'),
  tr('Context bytes')+' · '+v.ContextBytes,
  tr('Reply tokens')+' · '+v.ReplyTokens,
  '',tr('Sanitised language instruction'),v.Prompt
 ].join('\n');
}
wire('refresh-diagnostic',renderInference);
wire('language-test',async()=>{
 const ID=focus;
 let j=await call('language-test',{ID,Value:$('diagnostic-language').value});
 while(j.Status==='pending'){
  await new Promise(r=>setTimeout(r,350));
  j=await call('chat-poll',{ID,Other:j.ID});
 }
 $('language-result').textContent=j.Status==='complete'?j.Answer.Text+' · '+tr(j.Answer.Mode):tr('Reply cancelled.');
 await renderInference();
});
