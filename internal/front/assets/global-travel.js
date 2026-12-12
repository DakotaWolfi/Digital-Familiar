'use strict';
let hubURL='', hubSettingsDirty=false, hubReading, hubHospitalityReading=false, hubLocal, hubSnapshot, hubHomes;
const guestFocus=new URLSearchParams(location.search).get('guest');
const hubPendingReads=new Map();
let hubRateUntil=0,hubURLDirty=false,hubPersonalID='',hubPersonalTicket=0;
const providerOperations=new Set(['global-enroll','global-pair-device','global-sync','global-directory','global-depart','global-cancel','global-recall','global-retrieve']);
function hubSend(Action,fields){
 if(providerOperations.has(Action)&&Date.now()<hubRateUntil){
  const error=new Error('Travel Hub requests are rate limited.');error.code='rate-limit';error.retryAt=hubRateUntil;return Promise.reject(error);
 }
 const dedupe=Action==='global-sync'||Action==='global-directory';
 if(dedupe&&hubPendingReads.has(Action))return hubPendingReads.get(Action);
 const promise=call(Action,fields).catch(error=>{
  if(error.code==='rate-limit')hubRateUntil=Math.max(error.retryAt||0,hubRateUntil);
  throw error;
 }).finally(()=>{if(dedupe)hubPendingReads.delete(Action);});
 if(dedupe)hubPendingReads.set(Action,promise);
 return promise;
}
function hubOption(sel,value,text){const el=document.createElement('option');el.value=value;el.textContent=text;sel.append(el)}
function hubButton(text,fn){
 const b=node('button',text);
 b.onclick=async()=>{b.disabled=true;try{await fn()}catch(e){hubFeedback(tr(text)+' · '+hubError(e))}finally{await refreshHub();b.disabled=false}};
 return b;
}
const hubTripState={'queued':'Waiting for destination','visiting':'Visiting','waiting':'Resting in hub custody','done':'Returned'};
function hubFeedback(text){$('hub-feedback').textContent=tr(text)}
function hubError(error){
 if(error.code==='rate-limit')return tr('Travel Hub requests are rate limited.')+(error.retryAt?' '+tr('Rate limit ends')+' '+hubTime(error.retryAt/1000):'');
 if(error.code==='hub-busy')return tr('Travel sync in progress.');
 if(error.code==='travel-conflict')return tr('The Travel Hub rejected a conflicting change.')+' '+tr(error.message);
 return tr(error.message);
}
async function hubAction(label, fn){
 hubFeedback(label);try{const message=await fn();hubFeedback(message);}catch(e){hubFeedback([tr(label),hubError(e)].filter(Boolean).join(' · '));await refreshHub();}
}
const hospitalityOptions={Invitations:'Allow resident invitations',Communal:'Allow communal building visits',Collect:'Allow collecting unowned resources',Gifts:'Allow consensual gifts',Maintenance:'Allow communal maintenance'};
async function hubRead(action,fields={},limit=6000){
 const controller=new AbortController();
 const timeout=setTimeout(()=>controller.abort(),limit);
 try{return await call(action,fields,controller.signal)}finally{clearTimeout(timeout)}
}
async function loadHospitality(){
 const cfg=await hubRead('global-hospitality');
 $('hub-hospitality').replaceChildren();
 for(const field of Object.keys(hospitalityOptions)){const input=node('input');input.type='checkbox';input.id='hospitality-'+field;input.checked=cfg[field];const label=node('label');label.append(input,document.createTextNode(' '+tr(hospitalityOptions[field])));$('hub-hospitality').append(label);}
}
function hubHome(){
 const f=hubLocal?.Residents?.find(r=>r.ID===$('hub-familiar').value), line=$('hub-home');
 line.textContent=f?tr('Designated home')+' · '+name(f.Home)+'. '+tr(hubHomes?.includes(f.Home)?'Home is enrolled.':'Check or change the home in Familiar home.'):'';
 if(f){const link=node('a','Familiar home');link.href='/?id='+encodeURIComponent(f.ID)+'&home=1';line.append(document.createTextNode(' '),link);}
 const box=$('hub-temporary-home');box.disabled=!hubHomes?.includes(hubLocal?.Host.ID);
 if(box.disabled)box.checked=false;
 if(f&&hubPersonalID!==f.ID){
  hubPersonalID=f.ID;
  const ticket=++hubPersonalTicket;
  $('hub-personal-save').disabled=$('hub-shutdown-save').disabled=true;
  hubRead('global-familiar-settings',{ID:f.ID}).then(value=>{
   if(ticket!==hubPersonalTicket||$('hub-familiar').value!==f.ID)return;
   $('hub-personal').checked=value.Automatic;
   $('hub-shutdown-default').value=value.Shutdown;
   $('hub-personal-save').disabled=$('hub-shutdown-save').disabled=false;
  }).catch(e=>{if(ticket===hubPersonalTicket){hubPersonalID='';hubFeedback(hubError(e));}});
 }
}
const hubOperations={
 sync:'Travel sync',enroll:'Host enrollment',publish:'Publish heartbeat',poll:'Read trips',directory:'Find destinations',
 depart:'Start visit',cancel:'Cancel departure',lease:'Renew guest lease',surrender:'Release guest lease',
 recall:'Recall visitor','recover-at':'Approve retrieval','return-data':'Read return checkpoint',
 'commit-return':'Confirm return','ack-return':'Acknowledge return',gesture:'Record guest interaction',
 experience:'Record visitor experience','experience-status':'Confirm visitor experience'
};
const hubTime=at=>new Date(at*1000).toLocaleString();
function renderHubStatus(s,localStatus,hubCurrent,localCurrent){
 if(!s){
  $('hub-status').textContent=tr('Live Travel Hub connectivity is unknown.');
  return;
 }
 const connection=s.Connection;
 const live=!hubCurrent||!connection||connection==='stale'?'Live Travel Hub connectivity is unknown.':
  connection==='connected'?'Travel Hub connection confirmed.':
  connection==='rate-limit'?'Travel Hub requests are rate limited.':
  connection==='authentication'?'Travel Hub authentication failed.':
  'Travel Hub connection needs attention.';
 $('hub-status').textContent=[
  s.Household?tr('Hub enrolled')+' · '+s.Household:tr('Host is not enrolled'),
  s.Household?tr(live):'',
  s.LastContact?tr('Last confirmed trip status')+' '+hubTime(s.LastContact):'',
  s.LastSync?tr('Last successful travel sync')+' '+hubTime(s.LastSync):'',
  s.LastContact&&(!hubCurrent||!s.StatusFresh)?tr('Showing last known trip status.'):'',
  s.Pending?tr('Local travel journals')+' '+s.Pending:'',
  s.Household&&hubCurrent&&(s.Syncing||s.NextSyncAt)?(s.Syncing?tr('Travel sync in progress.'):tr('Next automatic sync')+' '+hubTime(s.NextSyncAt)):'',
  s.RetryAt&&hubCurrent?tr('Rate limit ends')+' '+hubTime(s.RetryAt):'',
  hubCurrent?s.Failure||'':''
 ].filter(Boolean).join(' · ');
 const ad=s.Admission||{};
 $('hub-admission').textContent=[
  s.Accepting?tr('Saved hosting enabled'):tr('Saved hosting disabled'),
  ad.PublishedAt?tr('Last published heartbeat')+' '+hubTime(ad.PublishedAt):tr('Awaiting first heartbeat'),
  ad.PublishedAt?tr(ad.Accepting?'Heartbeat accepted visitors':'Heartbeat did not accept arrivals'):'',
  ad.PublishedAt?ad.Free+' '+tr('slots reported at heartbeat'):'',
  ad.PublishedAt?tr(ad.Reason):'',
  localStatus?(localStatus.Guests?.length??0)+' '+tr(localCurrent?'active visitors':'visitors at last local check'):''
 ].filter(Boolean).join(' · ');
 const directory=s.Operations?.directory;
 $('hub-directory-status').textContent=[
  s.DirectoryAt?tr('Last destination search')+' '+hubTime(s.DirectoryAt):'',
  s.DirectoryChecked&&(!s.DirectoryFresh||!hubCurrent)?tr('Showing last known destinations. Search again to check availability.'):
   s.DirectoryChecked&&!s.Destinations?.length?tr('No eligible foreign hosts. Check the destination heartbeat, visitor permissions, and free capacity.'):'',
  hubCurrent?directory?.Message||'':''
 ].filter(Boolean).join(' · ');
 $('hub-operations').replaceChildren(...Object.entries(hubOperations).flatMap(([op,label])=>{
  const report=s.Operations?.[op];
  if(!report)return [];
  return [node('li',[
   tr(label),tr('Last attempt')+' '+hubTime(report.LastAttempt),
   report.LastSuccess?tr('Last success')+' '+hubTime(report.LastSuccess):tr('No successful attempt yet'),
   tr(report.Message),report.HTTP&&(!report.Message||!report.Message.includes('HTTP'))?'HTTP '+report.HTTP:''
  ].filter(Boolean).join(' · '))];
 }));
}
async function readHub(details){
 const [hub,local]=await Promise.allSettled([hubRead('global-status'),hubRead('status')]);
 const hubCurrent=hub.status==='fulfilled', localCurrent=local.status==='fulfilled';
 if(hubCurrent){hubSnapshot=hub.value;hubHomes=hubSnapshot.EnrolledHomes;hubRateUntil=(hubSnapshot.RetryAt||0)*1000;}
 if(localCurrent)hubLocal=local.value;
 const errors=[];
 if(!hubCurrent)errors.push(tr('Read local Travel Hub status')+' · '+tr(hub.reason.message));
 if(!localCurrent)errors.push(tr('Read local familiar status')+' · '+tr(local.reason.message));
 const report=$('hub-local-status');
 report.textContent=errors.join(' / ');
 report.hidden=!errors.length;
 renderHubStatus(hubSnapshot,hubLocal,hubCurrent,localCurrent);
 if(hubSnapshot&&hubLocal){
  if(details)renderHubControls(hubSnapshot,hubLocal);
  renderHubTrips(hubSnapshot,hubLocal,hubCurrent);
 }
}
async function refreshHub(details=true,periodic=false){
 if(hubReading)return hubReading;
 hubReading=readHub(details);
 try{await hubReading}finally{hubReading=null}
}
function renderHubControls(s,localStatus){
 $('hub-device-id').value=localStatus.Host.ID;
 if(s.URL&&s.URL!==hubURL&&!hubURLDirty&&document.activeElement!==$('hub-url')){$('hub-url').value=s.URL;hubURL=s.URL;}
 if(!hubSettingsDirty){$('hub-accept').checked=s.Accepting;$('hub-auto').checked=s.Automatic;}
 const selected=$('hub-familiar').value;
 $('hub-familiar').replaceChildren();
 for(const f of localStatus.Residents||[])hubOption($('hub-familiar'),f.ID,f.Name);
 if(selected)$('hub-familiar').value=selected;
 if($('hub-familiar').selectedIndex<0)$('hub-familiar').selectedIndex=0;
 hubHome();
 const destination=$('hub-destination').value;
 $('hub-destination').replaceChildren();
 for(const d of s.Destinations||[])hubOption($('hub-destination'),d.host,d.household_label+' · '+d.label+' · '+d.minutes+' min');
 if(destination)$('hub-destination').value=destination;
 if($('hub-destination').selectedIndex<0)$('hub-destination').selectedIndex=0;

}
let renderedHubTrips;
function renderHubTrips(s,localStatus,hubCurrent){
 const fingerprint=JSON.stringify([s.Journals,s.Owned,s.Guests,s.GuestActivities,hubCurrent,localStatus.Host.ID,!!localStatus.Residents?.length,uiLanguage,localStatus.Graphics,localStatus.ReducedMotion]);
 if(fingerprint===renderedHubTrips)return;
 renderedHubTrips=fingerprint;
 $('hub-journals').replaceChildren();
 for(const j of s.Journals||[]){
  const entry=node('li');
  entry.textContent=[j.Name,tr(j.Phase),j.ID].filter(Boolean).join(' · ');
  if(j.Phase==='departure pending')entry.append(hubButton('Cancel unpublished departure',()=>hubSend('global-cancel',{ID:j.ID})));
  $('hub-journals').append(entry);
 }
 $('hub-owned').replaceChildren();
 for(const t of s.Owned||[]){
  const line=node('li');
  line.textContent=[t.appearance.name,tr(t.state==='done'&&!t.acknowledged?'Return pending host confirmation':hubTripState[t.state]||t.state),tr('Checkpoint revision')+' '+t.revision,hubTime(t.last_sync),tr(t.home_online?'Home reported online':'Home reported offline'),t.state!=='done'&&t.recall?tr('Recall pending'):''].filter(Boolean).join(' · ');
  if(t.state!=='done') {
   const actions=node('div',undefined,'actions');
   if(!t.recall)actions.append(hubButton('Recall',()=>hubSend('global-recall',{ID:t.id})));
   if(t.retrieve_at!==localStatus.Host.ID)
    actions.append(hubButton('Approve retrieval here',async()=>{if(confirm(tr('Approve this trusted host for retrieval?')))await hubSend('global-retrieve',{ID:t.id})}));
   line.append(actions);
  }
  $('hub-owned').append(line);
 }
 $('hub-guests').replaceChildren();
 for(const t of s.Guests||[]){
  const line=node('li');line.id='visitor-'+t.id;
  const activity=hubCurrent?s.GuestActivities?.[t.id]:'paused';
  if(activity && activity!=='paused'){
   const img=node('img',undefined,'face portrait');img.width=52;img.height=52;img.alt='';
   const palette=['base','light','dark','ear','nose','eye','mark'].map(k=>t.appearance.palette?.[k]||'');
   img.src=spriteURL(palette,t.appearance.appearance,t.appearance.species,t.appearance.collar,activity);
   line.append(img);
  }
  const detail=[t.appearance.name,tr(hubTripState[t.state]||t.state),activity?tr(activity):'',tr('Checkpoint revision')+' '+t.revision].filter(Boolean).join(' · ');
  line.append(document.createTextNode(detail));
  if(activity && activity!=='paused' && (localStatus.Residents||[]).length){
   const interactions=node('div',undefined,'actions');
   for(const [allowed,title,gesture] of [[t.social,'Greet visitor','met-residents'],[t.souvenirs,'Offer virtual keepsake','souvenir']])
    if(allowed)interactions.append(hubButton(title,()=>hubAction('',async()=>{const result=await hubSend('global-gesture',{ID:t.id,Other:$('hub-familiar').value,Value:gesture});return result||'Keepsake recorded.';})));
   line.append(interactions);
  }
  if(activity && activity!=='paused'){
   const link=node('a','Interact in habitat');link.href='/habitat.html?guest='+encodeURIComponent(t.id);line.append(document.createTextNode(' '),link);
  }
  $('hub-guests').append(line);
 }
}
wire('hub-test',async()=>{
 const result=$('hub-test-result');
 result.textContent=tr('Testing Travel Hub HTTPS…');
 try {
  const report=await hubRead('global-test',{Target:$('hub-url').value},8000);
  result.textContent=tr(report.Message);
 } catch(e) { result.textContent=tr(e.message); }
});
wire('hub-pair-device',async()=>{
 const code=$('hub-device-code').value.trim();
 try{await hubSend('global-pair-device',{Target:$('hub-url').value,Text:code});hubURLDirty=false;await refreshHub();}
 finally{$('hub-device-code').value='';}
});
$('hub-device-id').onfocus=event=>event.target.select();
wire('hub-enroll',async()=>{
 const secret=$('hub-key').value.trim();
 try{await hubSend('global-enroll',{Target:$('hub-url').value,Text:secret});hubURLDirty=false;await refreshHub()}
 finally{$('hub-key').value=''}
});
wire('hub-sync',()=>hubAction('Refreshing Travel Hub…',async()=>{await hubSend('global-sync');await refreshHub();return 'Travel Hub status refreshed.';}));
$('hub-url').addEventListener('input',()=>{hubURLDirty=true;});
for(const id of ['hub-accept','hub-auto'])$(id).onchange=()=>{hubSettingsDirty=true;};
$('hub-familiar').onchange=hubHome;
wire('hub-hospitality-save',()=>hubAction('Saving hospitality…',async()=>{const cfg={};for(const field of Object.keys(hospitalityOptions))cfg[field]=$('hospitality-'+field).checked;await hubSend('global-hospitality',{Text:JSON.stringify(cfg)});return 'Visitor hospitality saved.';}));
wire('hub-save',()=>hubAction('Saving travel settings…',async()=>{
 const accepting=$('hub-accept').checked, automatic=$('hub-auto').checked;
 await hubSend('global-settings',{Value:'both',Reserve:accepting,Text:String(automatic)});
 if($('hub-accept').checked===accepting&&$('hub-auto').checked===automatic)hubSettingsDirty=false;await refreshHub();
 try{await hubSend('global-sync');return 'Travel settings saved and published.';}
 catch(e){return tr('Travel settings saved locally.')+' '+hubError(e);}
 finally{await refreshHub();}
}));
wire('hub-personal-save',async()=>{
 const ID=$('hub-familiar').value;if(!ID)throw Error('Select a familiar first.');
 await hubSend('global-personal',{ID,Reserve:$('hub-personal').checked});
 await refreshHub();
});
wire('hub-shutdown-save',async()=>{
 const ID=$('hub-familiar').value;if(!ID)throw Error('Select a familiar first.');
 await hubSend('global-shutdown-default',{ID,Value:$('hub-shutdown-default').value});
 hubFeedback('Shutdown default saved');
});
wire('hub-directory',()=>hubAction('Finding destinations…',async()=>{await hubSend('global-directory');await refreshHub();return 'Destination search finished.';}));
wire('hub-depart',async()=>{
 const ID=$('hub-familiar').value,Target=$('hub-destination').value;
 if(!ID||!Target)throw Error('Select a familiar and a destination first.');
 const Other=$('hub-temporary-home').checked?hubLocal.Host.ID:'';
 if(!confirm(tr(Other?'Start this visit and return to this host without changing the permanent home?':'Start an external visit for this familiar?')))return;
 await hubAction('Starting visit…',async()=>{let trip;try{trip=await hubSend('global-depart',{ID,Target,Other,Value:$('hub-minutes').value});}catch(e){if(e.message.includes('enroll-home-first'))return 'Open Familiar home to enroll or reassign the permanent home, or choose a temporary travel home.';throw e;}
  $('hub-temporary-home').checked=false;
  const receipt=trip.state==='pending'?'Departure recorded locally. Awaiting hub confirmation.':'Departure confirmed by the hub.';
  hubFeedback(receipt);
  try{await refreshHub();await refresh();}catch{}
  return receipt;});
});
const hubPanel=$('global-hub');
function refreshOpenHub(){
 if(!hubPanel.getClientRects().length)return;
 const active=document.activeElement;
 const editing=hubPanel.contains(active)&&active.matches('input, select, textarea, button');
 refreshHub(!editing,true).catch(e=>hubFeedback(e.message));
 if(!$('hub-hospitality').children.length&&!hubHospitalityReading){
  hubHospitalityReading=true;
  loadHospitality().catch(()=>{}).finally(()=>{hubHospitalityReading=false});
 }
}
hubPanel.addEventListener('toggle',()=>{if(hubPanel.open)refreshOpenHub()});
if(guestFocus){$('global-hub').open=true;refreshHub().then(()=>$('visitor-'+guestFocus)?.scrollIntoView()).catch(e=>hubFeedback(e.message));}
document.addEventListener('visibilitychange',()=>{if(hubPanel.open&&hubPanel.getClientRects().length&&!document.hidden)refreshOpenHub()});
setInterval(()=>{if(hubPanel.open&&hubPanel.getClientRects().length&&!document.hidden)refreshOpenHub()},7000);
