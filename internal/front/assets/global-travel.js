'use strict';
let hubURL='', hubSettingsDirty=false, hubReading=0, hubLocal, hubHomes;
const guestFocus=new URLSearchParams(location.search).get('guest');
function hubSend(Action,fields){return call(Action,fields)}
function hubOption(sel,value,text){const el=document.createElement('option');el.value=value;el.textContent=text;sel.append(el)}
function hubButton(text,fn){
 const b=node('button',text);
 b.onclick=async()=>{b.disabled=true;try{await fn();await refreshHub()}catch(e){$('hub-status').textContent=tr(e.message)}finally{b.disabled=false}};
 return b;
}
const hubTripState={'queued':'Waiting for destination','visiting':'Visiting','waiting':'Resting in hub custody','done':'Returned'};
function hubFeedback(text){$('hub-feedback').textContent=tr(text)}
async function hubAction(label, fn){
 hubFeedback(label);try{const message=await fn();hubFeedback(message);}catch(e){hubFeedback(e.message);}
}
const hospitalityOptions={Invitations:'Allow resident invitations',Communal:'Allow communal building visits',Collect:'Allow collecting unowned resources',Gifts:'Allow consensual gifts',Maintenance:'Allow communal maintenance'};
async function loadHospitality(){
 const cfg=await hubSend('global-hospitality');
 $('hub-hospitality').replaceChildren();
 for(const field of Object.keys(hospitalityOptions)){const input=node('input');input.type='checkbox';input.id='hospitality-'+field;input.checked=cfg[field];const label=node('label');label.append(input,document.createTextNode(' '+tr(hospitalityOptions[field])));$('hub-hospitality').append(label);}
}
function hubHome(){
 const f=hubLocal?.Residents?.find(r=>r.ID===$('hub-familiar').value), line=$('hub-home');
 line.textContent=f?tr('Designated home')+' · '+name(f.Home)+'. '+tr(hubHomes?.includes(f.Home)?'Home is enrolled.':'Check or change the home in Familiar home.'):'';
 if(f){const link=node('a','Familiar home');link.href='/?id='+encodeURIComponent(f.ID)+'&home=1';line.append(document.createTextNode(' '),link);}
 const box=$('hub-temporary-home');box.disabled=!hubHomes?.includes(hubLocal?.Host.ID);
 if(box.disabled)box.checked=false;
}
async function refreshHub(){
 const request=++hubReading;
 const [s,localStatus]=await Promise.all([hubSend('global-status'),call('status')]);
 if(request!==hubReading)return;
 hubLocal=localStatus;hubHomes=s.EnrolledHomes;
 if(s.URL&&s.URL!==hubURL&&document.activeElement!==$('hub-url')){$('hub-url').value=s.URL;hubURL=s.URL;}
 if(!hubSettingsDirty){$('hub-accept').checked=s.Accepting;$('hub-auto').checked=s.Automatic;}
 const ad=s.Admission||{};
 $('hub-admission').textContent=[s.Accepting?tr('Saved hosting enabled'):tr('Saved hosting disabled'),ad.PublishedAt?(ad.Accepting?tr('Last heartbeat accepted visitors'):tr('Last heartbeat did not accept arrivals')):tr('Awaiting first heartbeat'),(ad.Free??0)+' '+tr('slots available'),(localStatus.Guests?.length??0)+' '+tr('active visitors'),ad.Reason||'',s.RetryAt?tr('Rate limit ends')+' '+new Date(s.RetryAt*1000).toLocaleTimeString():''].filter(Boolean).join(' · ');
 $('hub-directory-status').textContent=s.DirectoryChecked&&!s.Destinations?.length?tr('No eligible foreign hosts. Check the destination heartbeat, visitor permissions, and free capacity.') : '';
 $('hub-status').textContent=[
  s.Household?tr('Hub enrolled')+' · '+s.Household:tr('Host is not enrolled'),
  s.LastContact?tr('Last connection')+' '+new Date(s.LastContact*1000).toLocaleString():'',
  s.Pending?tr('Local travel journals')+' '+s.Pending:'',s.Failure||''].filter(Boolean).join(' · ');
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
  line.textContent=[t.appearance.name,tr(t.state==='done'&&!t.acknowledged?'Return pending host confirmation':hubTripState[t.state]||t.state),tr('Checkpoint revision')+' '+t.revision,new Date(t.last_sync*1000).toLocaleString(),t.home_online?tr('Home online'):tr('Home offline'),t.recall?tr('Recall pending'):''].filter(Boolean).join(' · ');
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
  const activity=s.GuestActivities?.[t.id];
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
  const report=await hubSend('global-test',{Target:$('hub-url').value});
  result.textContent=tr(report.Message);
 } catch(e) { result.textContent=tr(e.message); }
});
wire('hub-enroll',async()=>{
 const secret=$('hub-key').value.trim();
 try{await hubSend('global-enroll',{Target:$('hub-url').value,Text:secret});await refreshHub()}
 finally{$('hub-key').value=''}
});
wire('hub-sync',()=>hubAction('Refreshing Travel Hub…',async()=>{await hubSend('global-sync');await refreshHub();return 'Travel Hub status refreshed.';}));
for(const id of ['hub-accept','hub-auto'])$(id).onchange=()=>{hubSettingsDirty=true;};
$('hub-familiar').onchange=hubHome;
wire('hub-hospitality-save',()=>hubAction('Saving hospitality…',async()=>{const cfg={};for(const field of Object.keys(hospitalityOptions))cfg[field]=$('hospitality-'+field).checked;await hubSend('global-hospitality',{Text:JSON.stringify(cfg)});return 'Visitor hospitality saved.';}));
wire('hub-save',()=>hubAction('Saving travel settings…',async()=>{
 const accepting=$('hub-accept').checked, automatic=$('hub-auto').checked;
 await hubSend('global-settings',{Value:'both',Reserve:accepting,Text:String(automatic)});
 if($('hub-accept').checked===accepting&&$('hub-auto').checked===automatic)hubSettingsDirty=false;await refreshHub();
 try{await hubSend('global-sync');await refreshHub();return 'Travel settings saved and published.';}catch(e){return 'Travel settings saved locally. '+e.message;}
}));
wire('hub-personal-save',async()=>{
 const ID=$('hub-familiar').value;if(!ID)throw Error('Select a familiar first.');
 await hubSend('global-personal',{ID,Reserve:$('hub-personal').checked});
 await refreshHub();
});
wire('hub-shutdown-save',async()=>{
 const ID=$('hub-familiar').value;if(!ID)throw Error('Select a familiar first.');
 await hubSend('global-shutdown-default',{ID,Value:$('hub-shutdown-default').value});
 $('hub-status').textContent=tr('Shutdown default saved');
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
$('global-hub').addEventListener('toggle',()=>{if($('global-hub').open){refreshHub().catch(e=>hubFeedback(e.message));if(!$('hub-hospitality').children.length)loadHospitality().catch(e=>hubFeedback(e.message));}});
if(guestFocus){$('global-hub').open=true;refreshHub().then(()=>$('visitor-'+guestFocus)?.scrollIntoView()).catch(e=>hubFeedback(e.message));}
setInterval(()=>{if($('global-hub').open&&!document.hidden&&!$('global-hub').contains(document.activeElement))refreshHub().catch(()=>{})},7000);
