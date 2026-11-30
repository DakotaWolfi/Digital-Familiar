'use strict';
let hubSettingsKey='';
function hubSend(Action,fields){return call(Action,fields)}
function hubOption(sel,value,text){const el=document.createElement('option');el.value=value;el.textContent=text;sel.append(el)}
function hubButton(text,fn){
 const b=node('button',text);
 b.onclick=async()=>{b.disabled=true;try{await fn();await refreshHub()}catch(e){$('hub-status').textContent=tr(e.message)}finally{b.disabled=false}};
 return b;
}
const hubTripState={'queued':'Waiting for destination','visiting':'Visiting','waiting':'Resting in hub custody','done':'Returned'};
async function refreshHub(){
 const [s,localStatus]=await Promise.all([hubSend('global-status'),call('status')]);
 const linkKey=[s.URL,s.Household,s.Accepting,s.Automatic].join('/');
 if(linkKey!==hubSettingsKey){
  hubSettingsKey=linkKey;
  if(s.URL)$('hub-url').value=s.URL;
  $('hub-accept').checked=s.Accepting;
  $('hub-auto').checked=s.Automatic;
 }
 $('hub-status').textContent=[
  s.Household?tr('Hub enrolled')+' · '+s.Household:tr('Host is not enrolled'),
  s.LastContact?tr('Last connection')+' '+new Date(s.LastContact*1000).toLocaleString():'',
  s.Pending?tr('Local travel journals')+' '+s.Pending:'',s.Failure||''].filter(Boolean).join(' · ');
 const selected=$('hub-familiar').value;
 $('hub-familiar').replaceChildren();
 for(const f of localStatus.Residents||[])hubOption($('hub-familiar'),f.ID,f.Name);
 if(selected)$('hub-familiar').value=selected;
 if($('hub-familiar').selectedIndex<0)$('hub-familiar').selectedIndex=0;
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
  const line=node('li');
  const activity=s.GuestActivities?.[t.id];
  if(activity && activity!=='paused'){
   const img=node('img',undefined,'face portrait');img.width=52;img.height=52;img.alt='';
   const palette=['base','light','dark','ear','nose','eye','mark'].map(k=>t.appearance.palette?.[k]||'');
   img.src=spriteURL(palette,t.appearance.appearance,t.appearance.species,undefined,activity);
   line.append(img);
  }
  const detail=[t.appearance.name,tr(hubTripState[t.state]||t.state),activity?tr(activity):'',tr('Checkpoint revision')+' '+t.revision].filter(Boolean).join(' · ');
  line.append(document.createTextNode(detail));
  if(activity && activity!=='paused' && (localStatus.Residents||[]).length){
   const interactions=node('div',undefined,'actions');
   for(const [allowed,title,gesture] of [[t.social,'Greet visitor','met-residents'],[t.souvenirs,'Offer virtual keepsake','souvenir']])
    if(allowed)interactions.append(hubButton(title,()=>hubSend('global-gesture',{ID:t.id,Other:$('hub-familiar').value,Value:gesture})));
   line.append(interactions);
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
wire('hub-sync',async()=>{await hubSend('global-sync');await refreshHub()});
wire('hub-save',async()=>{
 await hubSend('global-settings',{Value:'hosting',Reserve:$('hub-accept').checked});
 await hubSend('global-settings',{Value:'automatic',Reserve:$('hub-auto').checked});
 await refreshHub();
});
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
wire('hub-directory',async()=>{await hubSend('global-directory');await refreshHub()});
wire('hub-depart',async()=>{
 const ID=$('hub-familiar').value,Target=$('hub-destination').value;
 if(!ID||!Target)throw Error('Select a familiar and a destination first.');
 if(!confirm(tr('Start an external visit for this familiar?')))return;
 await hubSend('global-depart',{ID,Target,Value:$('hub-minutes').value});
 await refresh();await refreshHub();
});
$('global-hub').addEventListener('toggle',()=>{if($('global-hub').open)refreshHub().catch(e=>$('hub-status').textContent=e.message)});
setInterval(()=>{if($('global-hub').open&&!document.hidden&&!$('global-hub').contains(document.activeElement))refreshHub().catch(()=>{})},7000);
