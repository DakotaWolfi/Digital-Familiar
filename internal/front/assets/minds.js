'use strict';
let currentReply;
const selectors={Species:'species',Language:'speechlang',Inference:'modes',Model:'personalmodel',Speech:'speechmode',Verbosity:'speechlength',History:'savehistory',SpeechInterval:'speechinterval'};
function loadMind(f){
 let s={};
 try{s=JSON.parse(f.Preferences?.['digital-familiar/mind/1']?.[0]||'{}')}catch{}
 const options={Species:'wolf',Language:'en',Inference:'inherit',Model:'',Speech:'always',Verbosity:'brief',History:false,SpeechInterval:0,...s};
 if(!$('mindpanel').contains(document.activeElement)){
  for(const [key,id] of Object.entries(selectors)){
   if(key==='History')$(id).checked=options[key];else $(id).value=options[key];
  }
 }
 $('recentconversation').replaceChildren(...(options.Recent||[]).map(r=>node('li',(r.Role==='owner'?tr('You'):r.Role==='familiar'?f.Name:r.Role)+': '+r.Text)));
 $('keepconversation').hidden=!options.History;
}
wire('savemind',async()=>{
 const settings={};
 for(const [key,id] of Object.entries(selectors))settings[key]=key==='History'?$(id).checked:key==='SpeechInterval'?Number($(id).value):$(id).value;
 await call('mind-configure',{ID:focus,Text:JSON.stringify(settings)});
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
 localStorage.setItem('familiar-language',Value);location.reload();
});
const models={Engine:'engine',URL:'modelurl',Model:'hostmodel',Background:'modelbackground',Provide:'modelpeer',SharePrivateContext:'modelprivate',Workers:'modelworkers',MinimumRAMMiB:'modelram',ContextBytes:'modelcontext',ReplyTokens:'modelreply',TimeoutSeconds:'modeltimeout'};
const flags=new Set(['Provide','SharePrivateContext','Background']), numeric=new Set(['Workers','MinimumRAMMiB','ContextBytes','ReplyTokens','TimeoutSeconds']);
async function loadProvider(){
 const cfg=await call('config');
 for(const [key,id] of Object.entries(models)){
  if(flags.has(key))$(id).checked=!!cfg.Model[key];else $(id).value=cfg.Model[key]??0;
 }
 if(!$('interface-language').dataset.edited)$('interface-language').value=cfg.Language||'en';
}
$('providerpanel').ontoggle=()=>{if($('providerpanel').open)loadProvider().catch(e=>$('inferenceoutput').textContent=tr(e.message))};
wire('modelsave',async()=>{
 const cfg=await call('config');
 for(const [key,id] of Object.entries(models))cfg.Model[key]=flags.has(key)?$(id).checked:numeric.has(key)?Number($(id).value):$(id).value.trim();
 await call('configure',{Settings:cfg});$('inferenceoutput').textContent=tr('Settings saved.');
});
wire('modeltest',async()=>{
 const a=await call('inference-test');$('inferenceoutput').textContent=a.Text+' · '+a.TokensPerSecond.toFixed(1)+' tok/s · '+tr('Tier')+' '+a.Tier;
});
wire('modellist',async()=>{
 const values=await call('inference-models');
 for(const id of ['modelchoices','personalchoices'])$(id).replaceChildren(...values.map(v=>{const n=document.createElement('option');n.value=v;return n}));
 $('inferenceoutput').textContent=tr('Available models')+' · '+values.length;
});
wire('conversation',async()=>{
 const lines=await call('world',{ID:focus,Value:'conversation',Other:$('other').value});
 $('speech').textContent=lines.map(r=>r.Role+': '+r.Text).join('\n');
});
