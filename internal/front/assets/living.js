'use strict';
let keyboardPoint={x:500,y:650};
let inspected, targetObject, selectedPet, pointMode, spriteMeta, lastFrame=0, frameID;
const motions=new Map();
let cursorPoint=null;
const atlas=new Image();atlas.src='/wolves.png';
window.spriteMetaReady=()=>spriteMeta;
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
  $('response').textContent=tr('The v0.1 host supports talk and migration. Move this familiar to an updated host for the new interactions.');return;
 }
 inspected=v;selectedPet=f.ID;
 showVitals(v,source); $('spot').value=v.Life.Location||'home';
 const toys=$('objects'),oldToy=toys.value;toys.replaceChildren();for(const toy of v.Objects||[])if(!toy.Structure&&!toy.Hidden&&toy.State!=='stored'&&toy.State!=='carried'&&toy.State!=='buried')option(toys,toy.ID,toy.Kind);
 if([...toys.options].some(o=>o.value===oldToy))toys.value=oldToy;
 const dest=$('destination'),old=dest.dataset.choice;const ds=await call('destinations',{ID:f.ID});
 dest.replaceChildren();for(const d of ds||[]){option(dest,d.Host.ID,d.Host.Name+' · '+d.Detail);dest.lastChild.disabled=!d.Available}
 if([...dest.options].some(o=>o.value===old&&!o.disabled))dest.value=old;else{const first=[...dest.options].find(o=>!o.disabled);dest.value=first?.value||''}
 dest.onchange=()=>{dest.dataset.choice=dest.value};$('move').disabled=!dest.value;
 if($('worldview')?.open)window.workspace?.().catch(()=>{});
 if(!frameID)frameID=requestAnimationFrame(drawHabitat);
};
function showVitals(v,source){
 const f=v.Familiar;
 const life=v.Life;$('petname').textContent=f.Name;
 $('activitycaption').textContent=f.Name+' · '+tr(f.Schedule.Activity)+' · '+tr(f.Emotion);
 $('vitals').replaceChildren();
 detailLine('Residence',(source?.Host.ID===local.Host.ID?'On this device · ':'Remote · ')+v.Residence.Name);
 const own=(v.LocalResidents||[]).find(r=>r.ID===f.ID);
 if(own?.Scene?.Inside){const a=node('a','Look inside');a.href=houseLink(own.Scene.Inside);$('vitals').append(node('dt','Inside house'),node('dd'));$('vitals').lastChild.append(a);}
 detailLine('Home',name(f.Home));detailLine('Personality',f.Personality);detailLine('Mood',f.Emotion);
 detailLine('Energy / curiosity / affection',life.Energy+' / '+life.Interest+' / '+life.Affection);
 detailLine('Appetite',life.Appetite||0);
 detailLine('Current goal',tr(life.Goal||'Settle in'));detailLine('Why',tr(life.Reason||'Getting to know this host.'));
 if(life.Personal)detailLine('Personal project',tr(life.Personal.Kind));
 if(life.SocialStatus)detailLine('Social opportunities',tr(life.SocialStatus));
 detailLine('Resources','Tier '+v.Performance.Tier+' · '+Math.ceil(v.StateBytes/1024)+' KiB saved · '+v.Budget.RAMMiB+' MiB RAM budget');
 $('friends').replaceChildren(node('h3','Relationships'),...(Object.entries(f.Relationships||{}).map(([id,n])=>node('p',petName(id)+' · '+n))));
 $('journeys').replaceChildren(node('h3','Recent journeys'),...(f.History||[]).slice(-5).reverse().map(j=>node('p',name(j.From)+' → '+name(j.To)+' · '+j.Reason)));
 $('variables').textContent=JSON.stringify({epoch:f.Epoch,schedule:f.Schedule,energy:life.Energy,interest:life.Interest,nextChange:new Date(f.Schedule.Next*1000).toLocaleTimeString(),socialSession:life.Session,personality:f.Personality,performance:v.Performance,stateBytes:v.StateBytes},null,2);
}
function drawHabitat(ts){
 frameID=undefined;if(!focus||!inspected||document.hidden)return;
 frameID=requestAnimationFrame(drawHabitat);const fps=Math.max(3,artworkCadence(Math.min(24,inspected.Performance.FPS||12)));
 if(ts-lastFrame<1000/fps)return;const dt=Math.min(.2,(ts-lastFrame)/1000);lastFrame=ts;
 const cv=$('habitat'),c=cv.getContext('2d'),w=cv.width,h=cv.height,t=ts/1000;
 const dark=document.documentElement.dataset.theme==='dark';
 const sky=c.createLinearGradient(0,0,0,h);sky.addColorStop(0,dark?'#17242f':'#d7eae3');sky.addColorStop(1,dark?'#373b40':'#f9e8cb');c.fillStyle=sky;c.fillRect(0,0,w,h);
 c.fillStyle=dark?'#d3d9ce':'#ecd5a6';c.beginPath();c.arc(w*.8,42,22,0,Math.PI*2);c.fill();
 for(const [base,ampl,color] of (dark?[[109,18,'#394658'],[138,12,'#354f50'],[166,5,'#2a413a']]:[[109,18,'#a6c6b9'],[138,12,'#83a99b'],[166,5,'#587e70']])){
  c.fillStyle=color;c.beginPath();c.moveTo(0,h);for(let x=0;x<=w+8;x+=8)c.lineTo(x,base+Math.sin(x/79+base)*ampl+Math.cos(x/44)*ampl*.4);c.lineTo(w,h);c.fill();
 }
 for(const toy of inspected.Objects||[])window.drawWorldObject?.(c,toy,(.08+.84*toy.X/1000)*w,(.49+.46*toy.Y/1000)*h,ts);
 if(pointMode){c.strokeStyle='#fdfbed';c.lineWidth=2;c.strokeRect(w*keyboardPoint.x/1000-6,h*keyboardPoint.y/1000-6,12,12)}
 if(!spriteMeta||!atlas.complete)return;
 const residents=(inspected.LocalResidents||[]).filter(r=>!r.Scene?.Inside), me=residents.find(r=>r.ID===focus);
 const partner=residents.find(r=>me&&r.ID===me.Scene?.Partner&&r.Scene?.Session===me.Scene?.Session);
 const visible=partner?[me,partner,...residents.filter(r=>r.ID!==me.ID&&r.ID!==partner.ID)]:me?[me,...residents.filter(r=>r.ID!==me.ID)]:residents;
 for(const r of visible){
   if(!motions.has(r.ID))motions.set(r.ID,{x:.2+(parseInt(r.ID.slice(0,3),16)%60)/100,y:.88,right:true,next:0,activity:'',pose:'',since:t});
 }
 const speechBoxes=[];
 const previous=new Map(visible.map(r=>[r.ID,{...motions.get(r.ID)}]));
 for(const r of visible){
   const m=motions.get(r.ID),scene=r.Scene||{};
   if(scene.Exit&&m.exit!==scene.Exit.ID){const e=scene.Exit;m.exit=e.ID;m.x=.08+.84*e.X/1000;m.y=.49+.46*e.Y/1000;if(e.House){m.right=e.FaceRight;m.exitUntil=t+.8;}}
   if(m.activity!==r.Activity||m.work!==scene.Work){m.activity=r.Activity;m.work=scene.Work;m.next=0;m.tx=m.x;m.ty=m.y;m.arrived=false;}
   let move=false;
   let state=({'collecting':'walking','carrying':'walking','building':'playing','inspecting object':'thinking'})[r.Activity]||spriteMeta.aliases[r.Activity]||r.Activity;
   if((state==='standing'||!spriteMeta.states[state])&&spriteMeta.states[r.Emotion])state=r.Emotion;
   if(!spriteMeta.states[state])state='standing';
   const other=previous.get(scene.Partner);
   if(scene.HasTarget){
     m.tx=.08+.84*scene.X/1000;m.ty=.49+(scene.Y/1000)*.46;
     move=scene.Rendezvous||['collecting','carrying','settling','exploring','approaching','following','digging'].includes(r.Activity);
   } else if(other&&scene.Session&&!['sleeping','resting','sitting','recalling a memory'].includes(r.Activity)){ if(r.Activity==='approaching')state='walking';
     const side=r.ID<scene.Partner?-1:1;
     m.tx=other.x+side*.15;m.ty=other.y;move=true;
     if(['playing','exploring'].includes(r.Activity)&&(side===-1)===(Math.floor(t/5)%2===0)){m.tx=Math.floor(t/5)%2?.77:.23;m.ty=.9}
   } else if(r.Activity==='following' && cursorPoint){
     m.tx=cursorPoint.x;m.ty=cursorPoint.y;move=true;
   } else if(r.Activity==='settling'){
     m.tx=['right','corner'].includes(scene.Location)||scene.Goal==='reach my sleeping spot'?.87:.15;m.ty=.93;move=true;
   } else if(['walking','running','exploring','playing'].includes(r.Activity)){
     const toy=(inspected.Objects||[]).find(o=>o.ID===scene.Toy);
     if(toy){m.tx=.08+.84*toy.X/1000;m.ty=.49+.46*toy.Y/1000;}
     else if(t>=m.next){m.tx=.15+Math.random()*.7;m.ty=.77+Math.random()*.16;m.next=t+5+Math.random()*11;}
     move=true;
   }
   if(t<m.exitUntil){state="arriving";move=false}
   if(move&&!inspected.WorldPaused){
     m.tx=Math.max(.08,Math.min(.92,m.tx));m.ty=Math.max(.49,Math.min(.96,m.ty));
     const dx=(m.tx-m.x)*w,dy=(m.ty-m.y)*h,dist=Math.hypot(dx,dy);
     if(dist>2){
       const speed=(scene.Rendezvous?115:scene.HasTarget?64:['running','playing'].includes(r.Activity)?100:56)*(/quiet|shy|ruhig/i.test(r.Personality)?.72:1);
       const part=Math.min(1,dt*speed*Math.min(1,.3+dist/40)/dist);
       m.x+=dx/w*part;m.y+=dy/h*part;if(Math.abs(dx)>8&&t>=(m.turnAt||0)&&m.right!==(dx>0)){m.right=dx>0;m.turnAt=t+.55;}
       if(scene.Carry)state='carrying object';else if(speed>72)state='trotting';else if(state!=='running')state='walking';
     }else if(['walking','running','exploring'].includes(state))state='looking around';
   }
   const skill=activityArt[r.Activity];
   const artPose=state==='carrying object'?state:move&&!m.arrived&&state!=='looking around'&&['walking','running','trotting'].includes(state)?state:
    ['work','collect','gift','greet','play','happy'].includes(skill)?r.Activity:state;
   if(m.pose!==state){m.previous=m.pose;m.previousFrame=m.frame||0;m.pose=state;m.since=t}
   const def=spriteMeta.states[state],n=reducedMotion()?0:Math.floor((t-m.since)*1000/def.ms)%def.frames;
   c.save();c.translate(m.x*w,m.y*h);c.scale(m.right?1:-1,1);
   c.imageSmoothingEnabled=false;
   const mix=Math.max(0,Math.min(1,(t-m.since)/.18)),prev=spriteMeta.states[m.previous];
   if(!drawIllustrated(c,r,artPose,ts,-43,-76,86)){
   if(prev&&mix<1){c.globalAlpha=1-mix;c.drawImage(window.spriteFor?.(r)||atlas,m.previousFrame*32,prev.row*32,32,32,-43,-76,86,86);c.globalAlpha=mix}
   c.drawImage(window.spriteFor?.(r)||atlas,n*32,def.row*32,32,32,-43,-76,86,86);}c.restore();m.frame=n;
   if(r.Activity==='digging'&&scene.DirtParticles){c.fillStyle='#966b52';for(let i=0;i<5;i++){const n=(i+t*5)%5;c.fillRect(m.x*w-24+i*4,m.y*h-18-n*2,2,2)}}
   if(scene.Carry){
    const [mouthX,mouthY]=graphicsMode==='classic'?(def.anchors?.[n]?.mouth||[27,18]):[29,16];
    window.drawWorldObject?.(c,{...scene.Carry,State:'available'},m.x*w+(m.right?1:-1)*(mouthX-16)*86/32,m.y*h-76+mouthY*86/32,ts);
   }
   if(r.SpeechMode!=='disabled'&&scene.Speech){
    const elapsed=Date.now()/1000-scene.SpokenAt,limit=Math.min(28,Math.max(5,3+Array.from(scene.Speech).length/15));
    if(elapsed>=0&&elapsed<limit)habitatSpeech(c,scene.Speech,m.x*w,m.y*h-72,w,h,elapsed,speechBoxes);
   }
 }
}
function drawToy(c,toy,w,h){
 const x=7+toy.X/1000*(w-14),y=9+toy.Y/1000*(h-18);
 c.save();c.translate(x,y);
 c.fillStyle={ball:'#c9744c',component:'#527e66',puzzle:'#906d90',cushion:'#c59e72',treat:'#ab8056'}[toy.Kind]||'#6e8677';
 switch(toy.Kind){
 case 'ball':c.beginPath();c.arc(0,0,7,0,2*Math.PI);c.fill();c.fillStyle='#fae5b7';c.fillRect(-3,-4,4,2);break;
 case 'component':c.fillRect(-7,-4,14,8);c.fillStyle='#384f42';c.fillRect(-3,-2,6,4);for(let i=-5;i<=6;i+=4){c.fillRect(i,-7,1,3);c.fillRect(i,4,1,3)}break;
 case 'cushion':c.beginPath();c.ellipse(0,1,10,5,0,0,Math.PI*2);c.fill();break;
 case 'puzzle':c.fillRect(-6,-4,10,10);c.fillRect(-3,-7,4,5);c.fillRect(4,0,3,4);break;
 case 'treat':c.fillRect(-5,-2,10,4);for(let i of [-6,4]){c.fillRect(i,-4,3,3);c.fillRect(i,1,3,3)}break;
 }
 c.restore();
}
document.addEventListener('visibilitychange',()=>{if(!document.hidden&&!frameID)frameID=requestAnimationFrame(drawHabitat)});
async function trackTouch(event){
 if(!focus)return;const r=$('habitat').getBoundingClientRect();const x=event?.clientX!=null?Math.round(1000*(event.clientX-r.left)/r.width):keyboardPoint.x;const y=event?.clientY!=null?Math.round(1000*(event.clientY-r.top)/r.height):keyboardPoint.y;
 try{
  if(!pointMode){await engage('pet');return;}
  const Value=pointMode;pointMode=null;
  const placed=await call('object',{ID:focus,Value,Name:$('kind').value,Other:targetObject,X:Math.max(0,Math.min(1000,x)),Y:Math.max(0,Math.min(1000,y))});
  await refresh();
  if(placed?.ID)$('objects').value=placed.ID;
 }catch(e){$('response').textContent=tr(e.message)}
}
$('habitat').onpointermove=e=>{const r=$('habitat').getBoundingClientRect();cursorPoint={x:(e.clientX-r.left)/r.width,y:(e.clientY-r.top)/r.height}};
$('habitat').onclick=trackTouch;$('habitat').onkeydown=e=>{if(pointMode&&e.key.startsWith('Arrow')){e.preventDefault();const step=e.shiftKey?10:50;keyboardPoint.x=Math.max(0,Math.min(1000,keyboardPoint.x+({'ArrowLeft':-step,'ArrowRight':step}[e.key]||0)));keyboardPoint.y=Math.max(0,Math.min(1000,keyboardPoint.y+({'ArrowUp':-step,'ArrowDown':step}[e.key]||0)));$('response').textContent='Position '+keyboardPoint.x/10+'%, '+keyboardPoint.y/10+'%. Press Enter to place.';return}if(['Enter',' '].includes(e.key)){e.preventDefault();trackTouch()}}
for(const [id,verb] of [['place','place'],['relocate','move']])wire(id,()=>{targetObject=$('objects').value;if(verb==='move'&&!targetObject)throw Error('Choose a placed toy first.');pointMode=verb;keyboardPoint={x:500,y:650};$('response').textContent=tr('Tap the habitat to position the toy, or use the arrow keys and press Enter.');$('habitat').focus()});
wire('offer',()=>engage('toy',{Other:$('objects').value}));wire('removeobj',async()=>{if(!confirm(tr('Remove the selected virtual object?')))return;await call('object',{ID:focus,Value:'remove',Other:$('objects').value,Text:'remove virtual object'});await refresh()});
wire('savespot',()=>engage('location',{Text:$('spot').value}));
async function diagnostics(){
 const r=await call('diagnostics');
 const when=seconds=>seconds?new Date(seconds*1000).toLocaleString():'No successful connection recorded';
 const lines=[
   r.Name+' · '+r.HostID,'Runtime '+r.Runtime+' · protocol '+r.Protocol,
   (r.Hosting?'Ready for arrivals':'Admissions unavailable')+' · '+r.Available+' general slots',
   'IP addresses: '+(r.Addresses||[]).join(', '),'Peer listener: '+r.Listener,'Advertised address: '+r.Advertised,
   'Discovery: '+r.Discovery,'Last successful connection: '+when(r.LastConnection)
 ];
 if(r.AdmissionIssue)lines.push('Capacity: '+r.AdmissionIssue);
 for(const p of r.Peers||[]){
   lines.push('',p.Name+' · '+p.ID,p.Address+' · '+p.Authentication+' · '+p.Compatibility,
   'Latest route: '+(p.Transport||'awaiting peer')+' · '+(p.Slots<0?'capacity unknown':p.Slots+' slots'),
   'Incoming: '+when(p.Incoming),'Outgoing: '+when(p.Outgoing),
   'Last LAN advertisement: '+(p.Advertisement?when(p.Advertisement)+(Date.now()/1000-p.Advertisement>45?' (expired)':' (fresh)'):'none'),
   'Last authenticated return channel: '+(p.ReturnPath?when(p.ReturnPath):'none'));
   if(p.Advice)lines.push(p.Advice);
 }
 if(r.LastMigrationFailure)lines.push('','Last migration failure: '+r.LastMigrationFailure);
 for(const warning of r.Warnings||[])lines.push(warning);
 $('netinfo').textContent=lines.join('\n');
 const peer=$('netpeer'),old=peer.value;peer.replaceChildren();for(const p of r.Peers||[])option(peer,p.ID,p.Name+' · '+(p.Transport||'unverified'));if([...peer.options].some(o=>o.value===old))peer.value=old;
}
$('network').ontoggle=()=>{if($('network').open)diagnostics().catch(e=>$('notice').textContent=e.message)};
wire('netrefresh',diagnostics);wire('testpeer',async()=>{await call('test-connection',{ID:$('netpeer').value,Target:$('address').value.trim()});$('notice').textContent=tr('Direct TLS, household authentication and protocol checks passed.');await diagnostics();await refresh()});
wire('copydiag',async()=>{const r=await call('diagnostic-export'),text=JSON.stringify(r,null,2);$('exported').hidden=false;$('exported').value=text;try{await navigator.clipboard.writeText(text);$('notice').textContent=tr('Redacted report copied.')}catch{$('exported').select();$('notice').textContent=tr('The redacted report is selected for copying.')}});
wire('recover',async()=>{await call('recover');await diagnostics();await refresh()});
wire('pausehost',async()=>{const r=await call('evacuate',{Value:'persist'});showReport(r);await refresh()});wire('receivehost',async()=>{await call('resume');await refresh()});
setInterval(async()=>{if(!focus||!inspected||pointMode||document.hidden||document.activeElement?.matches('input, select, textarea'))return;try{const v=await call('inspect',{ID:focus});inspected=v;showVitals(v,{Host:v.Residence})}catch{}},4500);

function habitatSpeech(c,text,center,anchor,w,h,elapsed,boxes){
 c.save();c.font='13px system-ui';
 const lines=[], maxWidth=Math.min(230,w-18);
 for(const paragraph of text.split('\n')){
  let line='';
  for(const word of paragraph.trim().split(/\s+/u)){
   const joined=line?line+' '+word:word;
   if(c.measureText(joined).width<=maxWidth-16){line=joined;continue;}
   if(line)lines.push(line);
   line='';
   for(const char of word){if(c.measureText(line+char).width>maxWidth-16){lines.push(line);line='';}line+=char;}
  }
  if(line)lines.push(line);
 }
 if(lines.length>4)lines.splice(3,lines.length,'…');
 const width=Math.min(maxWidth,Math.max(24,...lines.map(s=>c.measureText(s).width+16)));
 const height=lines.length*16+12,x=Math.max(4,Math.min(w-width-4,center-width/2));
 let y=Math.max(4,Math.min(h-height-4,anchor-height+Math.max(0,1-elapsed*4)*6));
 for(const b of boxes)if(x<b.x+b.width&&x+width>b.x&&y<b.y+b.height&&y+height>b.y)y=Math.max(4,b.y-height-3);
 boxes.push({x,y,width,height});
 const dark=document.documentElement.dataset.theme==='dark';
 c.globalAlpha=Math.min(1,.5+elapsed*2);c.fillStyle=dark?'#1e322b':'#edf7ea';
 if(graphicsMode!=='classic'&&c.roundRect){
  c.strokeStyle=dark?'#8aa99e':'#688376';c.lineWidth=1;c.beginPath();c.roundRect(x,y,width,height,9);c.fill();c.stroke();
  const tip=Math.max(x+12,Math.min(x+width-12,center));
  c.beginPath();c.moveTo(tip-4,y+height-.5);c.lineTo(tip,y+height+6);c.lineTo(tip+4,y+height-.5);c.fill();
 }else c.fillRect(x,y,width,height);
 c.fillStyle=dark?'#e4f0e9':'#2f463d';
 lines.forEach((s,i)=>c.fillText(s,x+8,y+17+i*16,width-16));
 c.restore();
}
