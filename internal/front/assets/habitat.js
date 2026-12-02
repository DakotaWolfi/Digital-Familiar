'use strict';
const by=id=>document.getElementById(id);
const params=new URLSearchParams(location.search);
const low=params.get('mode')==='epaper'||params.get('mode')==='status';
if(low)document.body.classList.add('habitat-low');
const hash=new URLSearchParams(location.hash.slice(1));
if(hash.has('key')){sessionStorage.setItem('owner-key',hash.get('key'));history.replaceState(null,'',location.pathname+location.search);}
const key=sessionStorage.getItem('owner-key')||'';
let state, guestFocus=params.get('guest'), drag;
const routedGuest=guestFocus;
function companions(){return [...state?.Residents||[],...(state?.Guests||[]).filter(f=>f.Guest?.LeaseAt>Date.now())];}
function selectedGuest(){return companions().find(r=>r.Guest&&(routedGuest?r.Guest.Trip===routedGuest:r.ID===by('embedded-resident').value));}
function updateGuestControls(){
 const guest=selectedGuest();by('guest-controls').hidden=!guest;by('guest-unavailable').hidden=!routedGuest||!!guest;
 if(routedGuest){by('embedded-resident').hidden=true;by('embedded-inspect').hidden=true;by('embedded-pet').disabled=!guest;}
 if(guest){
  choice('guest-cargo',(guest.Guest.Cargo||[]).map(t=>[t.ID,tr(t.Kind)]));
  by('guest-heading').textContent=guest.Name;
  by('guest-activity').textContent=[tr('Visiting familiar'),guest.Guest.Origin,tr(guest.Activity)].filter(Boolean).join(' · ');
  const pic=by('guest-portrait'), image=portrait(guest);if(image&&pic.src!==image.src)pic.src=image.src;
  const detail=by('guest-detail'),status=guest.Guest.Feedback||'';
  if(detail.dataset.visitor!==guest.ID||detail.dataset.feedback!==status){
   detail.dataset.visitor=guest.ID;detail.dataset.feedback=status;detail.textContent=tr(status);
  }
 }
}
const pictures=new Map(),positions=new Map(),hits=[];
const canvas=by('embedded-world'),ctx=canvas.getContext('2d');
const viewWidth=canvas.width,viewHeight=canvas.height;
function configureHabitatCanvas(){
 const scale=graphicsMode==='full'&&!low?Math.min(2,devicePixelRatio||1):1;
 if(canvas.width!==viewWidth*scale||canvas.height!==viewHeight*scale){
  canvas.width=viewWidth*scale;canvas.height=viewHeight*scale;
 }
 ctx.setTransform(scale,0,0,scale,0,0);
}
function link(query=''){return '/'+query+'#key='+encodeURIComponent(key);}
by('embedded-dashboard').href=link();
async function control(Action,extra={}){
 const res=await fetch('/local',{method:'POST',headers:{Authorization:'Bearer '+key,'Content-Type':'application/json'},body:JSON.stringify({Action,...extra})});
 const r=await res.json();if(r.Error)throw Error(r.Error);return r.Data;
}
function asset(src){
 if(!pictures.has(src)){
  const img=new Image();img.src=src;img.onload=()=>paint(false);
  if(pictures.size>=96)pictures.delete(pictures.keys().next().value);
  pictures.set(src,img);
 }
 const img=pictures.get(src);return img.complete&&img.naturalWidth?img:null;
}
function portrait(f){
 const q=new URLSearchParams({portrait:drag?.id===f.ID&&drag.moved?'carried':f.Activity,species:f.Species,appearance:f.Appearance});
 if(f.Collar?.Style&&f.Collar.Style!=='none')q.set('collar',JSON.stringify(f.Collar));
 if(f.Palette?.length===7&&f.Palette.every(v=>/^#[0-9a-f]{6}$/i.test(v)))for(const p of f.Palette)q.append('rgb',p.slice(1));
 return asset(graphicsMode==='classic'?'/palette.png?'+q:illustratedURL(f,drag?.id===f.ID&&drag.moved?'carried':f.Activity,true));
}
function name(t){
 const b=t.Building,type=tr(b.Type);
 if(b.CustomName)return b.CustomName+' · '+type;
 return b.OwnerName?(uiLanguage==='de'?type+' von '+b.OwnerName:b.OwnerName+'’s '+type):type;
}
function choice(id,rows){
 const el=by(id),before=el.value;
 if(el.options.length===rows.length&&rows.every(([id,label],i)=>el.options[i].value===id&&el.options[i].textContent===label))return;
 el.replaceChildren(...rows.map(([id,label])=>new Option(label,id)));
 if(rows.some(([id])=>id===before))el.value=before;
}
function sign(text,x,y,limit=177,boxes=null){
 const available=Math.min(limit,viewWidth-8)-10;
 let label=text;
 if(ctx.measureText(label).width>available){
  const letters=Array.from(text);
  do{letters.pop();label=letters.join('')+'…';}while(letters.length&&ctx.measureText(label).width>available);
 }
 const w=ctx.measureText(label).width+10,l=Math.min(viewWidth-w-4,Math.max(4,x-w/2));
 if(boxes)for(let attempt=0;attempt<5&&boxes.some(b=>l<b.right&&l+w>b.left&&y<b.bottom&&y+16>b.top);attempt++)y=Math.max(2,Math.min(viewHeight-17,y+(attempt===3?-51:17)));
 const dark=document.documentElement.dataset.theme==='dark';
 ctx.fillStyle=low||!dark?'#eff7ed':'#1e322b';
 if(graphicsMode!=='classic'&&!low&&ctx.roundRect){
  ctx.beginPath();ctx.roundRect(l,y,w,16,6);ctx.fill();
 }else ctx.fillRect(l,y,w,14);
 ctx.fillStyle=low||!dark?'#284339':'#e4f0e9';ctx.fillText(label,l+5,y+11);
 return {left:l,right:l+w,top:y,bottom:y+16};
}
let backdrop, backdropTheme;
function illustratedLandscape(dark){
 if(backdrop&&backdropTheme===dark)return backdrop;
 backdrop=document.createElement('canvas');backdrop.width=viewWidth;backdrop.height=viewHeight;
 backdropTheme=dark;
 const c=backdrop.getContext('2d');
 const sky=c.createLinearGradient(0,0,0,viewHeight);
 sky.addColorStop(0,dark?'#142d37':'#a9cec3');sky.addColorStop(.64,dark?'#536563':'#fff0cc');
 sky.addColorStop(1,dark?'#334741':'#ccdeae');
 c.fillStyle=sky;c.fillRect(0,0,viewWidth,viewHeight);
 c.fillStyle=dark?'#e7e5c4':'#fff0bd';c.beginPath();c.arc(515,55,26,0,Math.PI*2);c.fill();
 for(const [ground,color,offset] of dark?[[135,'#3b5557',3],[193,'#435d56',4],[234,'#314b45',2]]:
  [[135,'#a4bfaa',3],[193,'#8cae8c',4],[234,'#b3c998',2]]){
  c.fillStyle=color;c.beginPath();c.moveTo(0,viewHeight);c.lineTo(0,ground);
  for(let x=0;x<=viewWidth;x+=16)c.lineTo(x,ground+Math.sin(x*.012+offset)*20+Math.cos(x*.023)*7);
  c.lineTo(viewWidth,viewHeight);c.fill();
 }
 c.fillStyle=dark?'#bacd9670':'#e5e9ba';
 for(let i=0;i<36;i++){
  const x=(i*111)%viewWidth,y=232+(i*37)%70;
  c.beginPath();c.ellipse(x,y,1.3+(i%3)*.65,.85,i%3,0,Math.PI*2);c.fill();
 }
 return backdrop;
}
function paint(move){
 if(!state)return;
 configureHabitatCanvas();
 const dark=document.documentElement.dataset.theme==='dark';
 if(graphicsMode!=='classic'&&!low){
  ctx.imageSmoothingEnabled=true;ctx.drawImage(illustratedLandscape(dark),0,0);
 }else{
  ctx.fillStyle=low?'#f4f4f4':dark?'#24332a':'#dce9ce';ctx.fillRect(0,0,viewWidth,viewHeight);
  ctx.fillStyle=low?'#ccc':dark?'#304737':'#b7d1a6';ctx.fillRect(0,viewHeight-48,viewWidth,48);
 }
 ctx.font='12px system-ui';ctx.imageSmoothingEnabled=false;hits.length=0;
 const labels=[];
 for(const t of state.Objects||[]){
  if(t.Hidden||['stored','carried','buried'].includes(t.State))continue;
  const x=28+t.X*584/1000,y=44+t.Y*218/1000;
  if(t.Kind==='pixel'){pixelArt(ctx,t,x,y,24);continue;}
  if(t.Building){
   const img=asset('/building.png?'+new URLSearchParams({kind:t.Kind,variant:t.Building.Variant,tier:t.Building.Tier}));
   if(!drawIllustratedWorld(ctx,t,x,y,()=>paint(false))&&img)ctx.drawImage(img,x-27,y-47,54,54);
   const title=name(t),label=sign(title,x,y+6,viewWidth*.62,labels);
   labels.push(label);
   hits.push({id:t.ID,building:true,x,y:y-10,r:28,title,label});
  }else{
   if(drawIllustratedWorld(ctx,t,x,y,()=>paint(false)))continue;
   ctx.fillStyle=t.Kind==='ball'?'#446da3':'#526657';ctx.fillRect(x-4,y-4,8,7);
  }
 }
 let index=0;
 for(const f of companions()){
  const i=index++;
  if(f.Scene?.Inside)continue;
  const active=['walking','exploring','playing','running','approaching','collecting','carrying','settling','following'].includes(f.Activity);
  const coordinates=f.Scene?.HasTarget?[f.Scene.X,f.Scene.Y]:f.Position;
  const [x,y]=coordinates?.some(v=>v!==0)?coordinates:[150+i*120%700,850];
  const wander=!low&&active&&!state.WorldPaused&&!f.Scene?.HasTarget&&!f.Scene?.Rendezvous?Math.sin(Date.now()/3000+i*2)*28:0;
  const target={x:28+x*584/1000+wander,y:44+y*218/1000};
  const initial=f.Scene?.HasTarget&&f.Position?.length===2?{x:28+f.Position[0]*584/1000,y:44+f.Position[1]*218/1000}:target;
  const current=drag?.id===f.ID&&drag.moved?drag.point:(positions.get(f.ID)||initial);
  const deltaX=target.x-current.x,deltaY=target.y-current.y;
  if(move&&!low&&drag?.id!==f.ID&&!reducedMotion()){
   const ease=graphicsMode==='full'?.07:.16;
   current.x+=deltaX*ease;current.y+=deltaY*ease;
   if(Math.abs(deltaX)>10)current.right=deltaX>0;
  }else if(move&&reducedMotion()&&drag?.id!==f.ID){
   current.x=target.x;current.y=target.y;
  }
  positions.set(f.ID,current);
  const img=portrait(f);
  const still=Math.hypot(deltaX,deltaY)<4;
  let activity=drag?.id===f.ID&&drag.moved?'carried':f.Scene?.Carry&&active?'carrying object':f.Activity;
  if(still&&active&&['walk','run','carry'].includes(activityArt[activity]))activity='standing';
  const face=graphicsMode!=='classic'&&current.right===false?-1:1;
  ctx.save();ctx.translate(current.x,current.y);ctx.scale(face,1);
  if((low||!drawIllustrated(ctx,f,activity,performance.now(),-28,-42,56,()=>paint(false)))&&img)ctx.drawImage(img,-28,-42,56,56);
  ctx.restore();
  if(f.Scene?.Carry){
   const item=f.Scene.Carry,x=current.x+21*face,y=current.y-10;
   if(!pixelArt(ctx,item,x,y,16))drawIllustratedWorld(ctx,{...item,State:'available'},x,y,()=>paint(false));
  }
  sign(f.Name+(f.Guest?' · '+tr('visiting'):''),current.x,current.y+9);
  if(!low&&f.Scene?.Speech&&Date.now()/1000-f.Scene.SpokenAt<7)sign(f.Scene.Speech,current.x,Math.max(3,current.y-53));
  hits.push({id:f.ID,x:current.x,y:current.y-12,r:28});
 }
}
async function refreshHabitat(){
 try{
  state=await control('status');
  if(state.Theme&&loadTheme()!==state.Theme){localStorage.setItem(themeKey,state.Theme);applyTheme();}
  applyGraphics(state.Graphics,state.ReducedMotion);
  if(state.Language&&state.Language!==uiLanguage)await initLocale(state.Language);
  by('habitat-host').textContent=state.Host.Name;
  by('habitat-status').textContent=state.Current+' '+tr(state.Current===1?'local resident':'local residents');
  choice('embedded-resident',companions().map(f=>[f.ID,f.Name+' · '+tr(f.Guest?'visiting':f.Activity)]));
  choice('guest-resident',(state.Residents||[]).map(f=>[f.ID,f.Name]));
  choice('guest-object',(state.Objects||[]).filter(t=>!t.Structure&&!t.Hidden&&!t.Locked&&t.State==='available').map(t=>[t.ID,t.Name+' · '+(t.OwnerLabel||tr('unowned'))]));
  const requested=guestFocus&&companions().find(r=>r.Guest?.Trip===guestFocus);
  if(requested)by('embedded-resident').value=requested.ID;
  updateGuestControls();
  choice('embedded-building',(state.Objects||[]).filter(t=>t.Building&&!t.Hidden&&t.Progress===100).map(t=>[t.ID,name(t)]));
  updateBuildingTitle();
  const alive=new Set(companions().map(r=>r.ID));for(const id of positions.keys())if(!alive.has(id))positions.delete(id);
  if(low)positions.clear();
  paint(true);
 }catch(e){by('habitat-status').textContent=tr(e.message)}
}
by('embedded-pet').onclick=async()=>{
 const ID=routedGuest?selectedGuest()?.ID:by('embedded-resident').value;if(!ID)return;
 try{await control('engage',{ID,Value:'pet'});await refreshHabitat()}catch(e){by('habitat-status').textContent=tr(e.message)}
};
by('embedded-resident').onchange=updateGuestControls;
by('embedded-inspect').onclick=()=>{const id=by('embedded-resident').value;if(selectedGuest()){updateGuestControls();by('guest-controls').scrollIntoView();}else if(id)location.assign(link('?id='+encodeURIComponent(id)))};
by('embedded-building-open').onclick=()=>{const id=by('embedded-building').value;if(id)location.assign(link('?house='+encodeURIComponent(id)))};
const buildingSelect=by('embedded-building');
function updateBuildingTitle(){buildingSelect.title=buildingSelect.selectedOptions[0]?.textContent||'';}
buildingSelect.addEventListener('change',updateBuildingTitle);
function buildingHit(hit,p){
 return hit.label&&p.x>=hit.label.left&&p.x<=hit.label.right&&p.y>=hit.label.top&&p.y<=hit.label.bottom;
}
function canvasPoint(e){const r=canvas.getBoundingClientRect();return {x:(e.clientX-r.left)*viewWidth/r.width,y:(e.clientY-r.top)*viewHeight/r.height};}
canvas.onpointerdown=e=>{
 const p=canvasPoint(e),hit=[...hits].reverse().find(h=>buildingHit(h,p)||Math.hypot(h.x-p.x,h.y-p.y)<h.r);
 if(!hit)return;
 if(hit.building){buildingSelect.value=hit.id;updateBuildingTitle();return;}
 if(routedGuest&&hit.id!==selectedGuest()?.ID)return;
 by('embedded-resident').value=hit.id;updateGuestControls();
 if(!selectedGuest()||low)return;
 drag={id:hit.id,start:p,point:p,moved:false};canvas.setPointerCapture(e.pointerId);
};
canvas.onpointerleave=()=>{canvas.removeAttribute('title');};
canvas.onpointermove=e=>{
 const p=canvasPoint(e);
 if(!drag){const hit=[...hits].reverse().find(h=>h.building&&(buildingHit(h,p)||Math.hypot(h.x-p.x,h.y-p.y)<h.r));canvas.title=hit?.title||'';return;}
 if(!drag.moved&&Math.hypot(p.x-drag.start.x,p.y-drag.start.y)>8){drag.moved=true;drag.hold=control('world',{Value:'desktop-hold',ID:drag.id}).catch(()=>{});}if(drag.moved){drag.point={x:Math.max(28,Math.min(612,p.x)),y:Math.max(46,Math.min(280,p.y))};paint(false);}};
canvas.onpointerup=async()=>{if(!drag)return;const d=drag;drag=null;try{if(d.moved){await d.hold;await control('world',{ID:d.id,Value:'desktop-place',X:Math.round((d.point.x-28)*1000/584),Y:Math.round(Math.max(0,Math.min(218,d.point.y-44))*1000/218)});}else await interaction('engage','pet');await refreshHabitat();}catch(e){by('guest-detail').textContent=tr(e.message);}};
canvas.onpointercancel=canvas.onlostpointercapture=()=>{if(drag){const d=drag;drag=null;if(d.moved)Promise.resolve(d.hold).then(()=>control('world',{ID:d.id,Value:'desktop-cancel'})).catch(()=>{});}};
async function interaction(action,value){
 const g=selectedGuest();if(!g)return;
 const object=by('guest-object').value,actor=by('guest-resident').value,building=by('embedded-building').value;
 const res=await control(action,{ID:g.ID,Value:value,Other:action==='engage'?object:actor,Target:value==='guest-offer'?by('guest-cargo').value:['collect','gift-offer'].includes(value)?object:building});
 await refreshHabitat();if(res)by('guest-detail').textContent=tr(res);
}
for(const button of document.querySelectorAll('[data-guest-action], [data-guest-engage]'))button.onclick=async()=>{button.disabled=true;try{await interaction(button.dataset.guestAction?'global-visitor':'engage',button.dataset.guestAction||button.dataset.guestEngage);}catch(e){by('guest-detail').textContent=tr(e.message);}finally{button.disabled=false;}};
localeReady.then(()=>refreshHabitat());
setInterval(()=>{if(!document.hidden)refreshHabitat()},low?30000:2800);
if(!low){
 let lastPaint=0;
 function animateHabitat(ts){
  if(!document.hidden&&ts-lastPaint>=1000/artworkCadence(graphicsMode==='full'?24:8)){
   lastPaint=ts;paint(true);
  }
  requestAnimationFrame(animateHabitat);
 }
 requestAnimationFrame(animateHabitat);
}

addEventListener('familiar-theme',()=>paint(false));
