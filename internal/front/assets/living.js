'use strict';
let inspected, targetObject, selectedPet, pointMode, spriteMeta, lastFrame=0, walkX=.42, frameID;
const atlas=new Image();atlas.src='/wolves.png';
fetch('/animations.json').then(r=>r.json()).then(data=>{spriteMeta=data;});
const verbs=[['Pet','pet'],['Play','play'],['Give attention','attention'],['Invite to follow','follow'],['What are you doing?','activity'],['How do you feel?','mood'],['Recall a memory','recall'],['Rest','rest'],['Sleep','sleep']];
async function engage(value,extra={}){
 const msg=await call('engage',{ID:focus,Value:value,...extra});$('response').textContent=msg;
 await refresh();return msg;
}
for(const [caption,value] of verbs){
 const b=node('button',caption);b.onclick=async()=>{try{await engage(value)}catch(e){$('response').textContent=e.message}};$('care').append(b);
}
function detailLine(label,text){$('vitals').append(node('dt',label),node('dd',String(text)))}
window.updateLiving=async function(f,source){
 let v;
 try{v=await call('inspect',{ID:f.ID})}catch(e){
  if(source?.ReturnPath)throw e;
  $('activitycaption').textContent='Legacy host · '+f.Schedule.Activity;
  $('vitals').replaceChildren();detailLine('Current host',source?.Host.Name||'unavailable');detailLine('Activity',f.Schedule.Activity);
  $('response').textContent='The v0.1 host supports talk and migration. Move this familiar to an updated host for the new interactions.';return;
 }
 inspected=v;selectedPet=f.ID;
 const life=v.Life;$('activitycaption').textContent=f.Name+' · '+f.Schedule.Activity+' · '+f.Emotion;
 $('vitals').replaceChildren();
 detailLine('Residence',(source?.Host.ID===local.Host.ID?'On this device · ':'Remote · ')+v.Residence.Name);
 detailLine('Home',name(f.Home));detailLine('Personality',f.Personality);detailLine('Mood',f.Emotion);
 detailLine('Energy / curiosity / affection',life.Energy+' / '+life.Interest+' / '+life.Affection);
 detailLine('Current goal',life.Goal||'Settle in');detailLine('Why',life.Reason||'Getting to know this host.');
 detailLine('Resources','Tier '+v.Performance.Tier+' · '+Math.ceil(v.StateBytes/1024)+' KiB saved · '+v.Budget.RAMMiB+' MiB RAM budget');
 $('friends').replaceChildren(node('h3','Relationships'),...(Object.entries(f.Relationships||{}).map(([id,n])=>node('p',petName(id)+' · '+n))));
 $('journeys').replaceChildren(node('h3','Recent journeys'),...(f.History||[]).slice(-5).reverse().map(j=>node('p',name(j.From)+' → '+name(j.To)+' · '+j.Reason)));
 $('variables').textContent=JSON.stringify({epoch:f.Epoch,schedule:f.Schedule,energy:life.Energy,interest:life.Interest,nextChange:new Date(f.Schedule.Next*1000).toLocaleTimeString(),socialSession:life.Session,personality:f.Personality,performance:v.Performance,stateBytes:v.StateBytes},null,2);
 $('spot').value=life.Location||'home';
 const toys=$('objects'),oldToy=toys.value;toys.replaceChildren();for(const toy of v.Objects||[])option(toys,toy.ID,toy.Kind);
 if([...toys.options].some(o=>o.value===oldToy))toys.value=oldToy;
 const dest=$('destination'),old=dest.dataset.choice;const ds=await call('destinations',{ID:f.ID});
 dest.replaceChildren();for(const d of ds||[]){option(dest,d.Host.ID,d.Host.Name+' · '+d.Detail);dest.lastChild.disabled=!d.Available}
 if([...dest.options].some(o=>o.value===old&&!o.disabled))dest.value=old;else{const first=[...dest.options].find(o=>!o.disabled);dest.value=first?.value||''}
 dest.onchange=()=>{dest.dataset.choice=dest.value};$('move').disabled=!dest.value;
 if(!frameID)frameID=requestAnimationFrame(drawHabitat);
};
function drawHabitat(ts){
 frameID=undefined;if(!focus||!inspected||document.hidden)return;
 frameID=requestAnimationFrame(drawHabitat);const fps=Math.max(3,Math.min(24,inspected.Performance.FPS||12));
 if(ts-lastFrame<1000/fps)return;const dt=Math.min(.2,(ts-lastFrame)/1000);lastFrame=ts;
 const cv=$('habitat'),c=cv.getContext('2d'),w=cv.width,h=cv.height,t=ts/1000;
 const sky=c.createLinearGradient(0,0,0,h);sky.addColorStop(0,'#d7eae3');sky.addColorStop(1,'#f9e8cb');c.fillStyle=sky;c.fillRect(0,0,w,h);
 c.fillStyle='#ecd5a6';c.beginPath();c.arc(w*.8,42,22,0,Math.PI*2);c.fill();
 for(const [base,ampl,color] of [[109,18,'#a6c6b9'],[138,12,'#83a99b'],[166,5,'#587e70']]){
  c.fillStyle=color;c.beginPath();c.moveTo(0,h);for(let x=0;x<=w+8;x+=8)c.lineTo(x,base+Math.sin(x/79+base)*ampl+Math.cos(x/44)*ampl*.4);c.lineTo(w,h);c.fill();
 }
 for(const toy of inspected.Objects||[]){const x=6+toy.X/1000*(w-12),y=12+toy.Y/1000*(h-24);c.fillStyle={ball:'#c9744c',component:'#527e66',puzzle:'#906d90',cushion:'#c59e72',treat:'#ab8056'}[toy.Kind];c.fillRect(x-6,y-4,13,9);c.fillStyle='#334d44';if(toy.Kind==='component'){for(let i=-5;i<=6;i+=4){c.fillRect(x+i,y-7,1,3);c.fillRect(x+i,y+5,1,3)}}else c.fillRect(x-3,y-2,4,3)}
 if(!spriteMeta||!atlas.complete)return;
 const residents=inspected.LocalResidents||[];const me=residents.find(r=>r.ID===focus);if(!me)return;
 const walking=['walking','running','following','exploring','playing','settling'].includes(me.Activity);
 const target=walking?.43+.2*Math.sin(Math.floor(t/8)*2.23):walkX;walkX+=Math.sign(target-walkX)*Math.min(Math.abs(target-walkX),dt*.13);
 function render(r,x,y){let state=spriteMeta.aliases[r.Activity]||r.Activity;if(!spriteMeta.states[state])state=spriteMeta.states[r.Emotion]?r.Emotion:'standing';const def=spriteMeta.states[state];c.imageSmoothingEnabled=false;const n=Math.floor(ts/def.ms)%def.frames;c.drawImage(atlas,n*32,def.row*32,32,32,x-43,y-82,86,86)}
 render(me,walkX*w,h-9);
 const other=residents.find(r=>r.ID===me.Scene?.Partner&&r.Scene?.Session===me.Scene?.Session);if(other){const offset=me.ID<other.ID?1:-1;render(other,Math.max(48,Math.min(w-48,walkX*w+offset*(87+8*Math.sin(t)))),h-12)}
}
document.addEventListener('visibilitychange',()=>{if(!document.hidden&&!frameID)frameID=requestAnimationFrame(drawHabitat)});
async function trackTouch(event){
 if(!focus)return;const r=$('habitat').getBoundingClientRect();const x=event?.clientX!=null?Math.round(1000*(event.clientX-r.left)/r.width):500;const y=event?.clientY!=null?Math.round(1000*(event.clientY-r.top)/r.height):650;
 try{if(pointMode){const value=pointMode;pointMode=null;await call('object',{ID:focus,Value:value,Name:$('kind').value,Other:targetObject,X:Math.max(0,Math.min(1000,x)),Y:Math.max(0,Math.min(1000,y))});await refresh()}else await engage('pet')}catch(e){$('response').textContent=e.message}
}
$('habitat').onclick=trackTouch;$('habitat').onkeydown=e=>{if(['Enter',' '].includes(e.key)){e.preventDefault();trackTouch()}}
for(const [id,verb] of [['place','place'],['relocate','move']])wire(id,()=>{targetObject=$('objects').value;if(verb==='move'&&!targetObject)throw Error('Choose a placed toy first.');pointMode=verb;$('response').textContent='Tap the habitat to position the toy, or press Enter there for the centre.';$('habitat').focus()});
wire('offer',()=>engage('toy',{Other:$('objects').value}));wire('removeobj',async()=>{await call('object',{ID:focus,Value:'remove',Other:$('objects').value});await refresh()});
wire('savespot',()=>engage('location',{Text:$('spot').value}));
async function diagnostics(){
 const r=await call('diagnostics');$('netinfo').textContent=JSON.stringify(r,null,2);
 const peer=$('netpeer'),old=peer.value;peer.replaceChildren();for(const p of r.Peers||[])option(peer,p.ID,p.Name+' · '+(p.Transport||'unverified'));if([...peer.options].some(o=>o.value===old))peer.value=old;
}
$('network').ontoggle=()=>{if($('network').open)diagnostics().catch(e=>$('notice').textContent=e.message)};
wire('netrefresh',diagnostics);wire('testpeer',async()=>{await call('test-connection',{ID:$('netpeer').value,Target:$('address').value.trim()});$('notice').textContent='Direct TLS, household authentication and protocol checks passed.';await diagnostics();await refresh()});
wire('copydiag',async()=>{const r=await call('diagnostic-export'),text=JSON.stringify(r,null,2);$('exported').hidden=false;$('exported').value=text;try{await navigator.clipboard.writeText(text);$('notice').textContent='Redacted report copied.'}catch{$('exported').select();$('notice').textContent='The redacted report is selected for copying.'}});
wire('recover',async()=>{await call('recover');await diagnostics();await refresh()});
wire('pausehost',async()=>{const r=await call('evacuate',{Value:'persist'});showReport(r);await refresh()});wire('receivehost',async()=>{await call('resume');await refresh()});
setInterval(async()=>{if(!focus||!inspected||pointMode||document.hidden||document.activeElement?.matches('input, select, textarea'))return;try{const v=await call('inspect',{ID:focus});inspected=v;$('activitycaption').textContent=v.Familiar.Name+' · '+v.Familiar.Schedule.Activity+' · '+v.Familiar.Emotion}catch{}},4500);
