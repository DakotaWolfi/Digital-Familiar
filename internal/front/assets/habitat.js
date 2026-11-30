'use strict';
const by=id=>document.getElementById(id);
const params=new URLSearchParams(location.search);
const low=params.get('mode')==='epaper'||params.get('mode')==='status';
if(low)document.body.classList.add('habitat-low');
const hash=new URLSearchParams(location.hash.slice(1));
if(hash.has('key')){sessionStorage.setItem('owner-key',hash.get('key'));history.replaceState(null,'',location.pathname+location.search);}
const key=sessionStorage.getItem('owner-key')||'';
let state;
const pictures=new Map(),positions=new Map(),hits=[];
const canvas=by('embedded-world'),ctx=canvas.getContext('2d');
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
 const q=new URLSearchParams({portrait:f.Activity,species:f.Species,appearance:f.Appearance});
 if(f.Collar?.Style&&f.Collar.Style!=='none')q.set('collar',JSON.stringify(f.Collar));
 if(f.Palette?.length===7&&f.Palette.every(v=>/^#[0-9a-f]{6}$/i.test(v)))for(const p of f.Palette)q.append('rgb',p.slice(1));
 return asset('/palette.png?'+q);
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
function sign(text,x,y){
 const w=Math.min(177,ctx.measureText(text).width+8),l=Math.min(canvas.width-w-4,Math.max(4,x-w/2));
 ctx.fillStyle=low?'#fff':'#19382b';ctx.fillRect(l,y,w,14);
 ctx.fillStyle=low?'#111':'#f1f5e4';ctx.fillText(text,l+4,y+10,w-8);
}
function paint(move){
 if(!state)return;
 ctx.fillStyle=low?'#f4f4f4':'#dce9ce';ctx.fillRect(0,0,canvas.width,canvas.height);
 ctx.fillStyle=low?'#ccc':'#b7d1a6';ctx.fillRect(0,canvas.height-48,canvas.width,48);
 ctx.font='12px system-ui';ctx.imageSmoothingEnabled=false;hits.length=0;
 for(const t of state.Objects||[]){
  if(t.Hidden||['stored','carried','buried'].includes(t.State))continue;
  const x=28+t.X*584/1000,y=44+t.Y*218/1000;
  if(t.Building){
   const img=asset('/building.png?'+new URLSearchParams({kind:t.Kind,variant:t.Building.Variant,tier:t.Building.Tier}));
   if(img)ctx.drawImage(img,x-27,y-47,54,54);
   sign(name(t),x,y+6);
   hits.push({id:t.ID,building:true,x,y:y-10,r:28});
  }else{
   ctx.fillStyle=t.Kind==='ball'?'#446da3':'#526657';ctx.fillRect(x-4,y-4,8,7);
  }
 }
 let index=0;
 for(const f of state.Residents||[]){
  const i=index++;
  if(f.Scene?.Inside)continue;
  const active=['walking','exploring','playing','running','approaching','collecting','carrying','settling','following'].includes(f.Activity);
  const coordinates=f.Scene?.HasTarget?[f.Scene.X,f.Scene.Y]:f.Position;
  const [x,y]=coordinates?.some(v=>v!==0)?coordinates:[150+i*120%700,850];
  const wander=!low&&active&&!state.WorldPaused&&!f.Scene?.HasTarget?Math.sin(Date.now()/3000+i*2)*28:0;
  const target={x:28+x*584/1000+wander,y:44+y*218/1000};
  const current=positions.get(f.ID)||target;
  if(move&&!low){current.x+=(target.x-current.x)*.16;current.y+=(target.y-current.y)*.16;}
  positions.set(f.ID,current);
  const img=portrait(f);
  if(img)ctx.drawImage(img,current.x-28,current.y-42,56,56);
  sign(f.Name,current.x,current.y+9);
  hits.push({id:f.ID,x:current.x,y:current.y-12,r:28});
 }
}
async function refreshHabitat(){
 try{
  state=await control('status');
  if(state.Language&&state.Language!==uiLanguage)await initLocale(state.Language);
  by('habitat-host').textContent=state.Host.Name;
  by('habitat-status').textContent=state.Current+' '+tr(state.Current===1?'local resident':'local residents');
  choice('embedded-resident',(state.Residents||[]).map(f=>[f.ID,f.Name+' · '+tr(f.Activity)]));
  choice('embedded-building',(state.Objects||[]).filter(t=>t.Building&&!t.Hidden&&t.Progress===100).map(t=>[t.ID,name(t)]));
  const alive=new Set((state.Residents||[]).map(r=>r.ID));for(const id of positions.keys())if(!alive.has(id))positions.delete(id);
  if(low)positions.clear();
  paint(true);
 }catch(e){by('habitat-status').textContent=tr(e.message)}
}
by('embedded-pet').onclick=async()=>{
 const ID=by('embedded-resident').value;if(!ID)return;
 try{await control('engage',{ID,Value:'pet'});await refreshHabitat()}catch(e){by('habitat-status').textContent=tr(e.message)}
};
by('embedded-inspect').onclick=()=>{const id=by('embedded-resident').value;if(id)location.assign(link('?id='+encodeURIComponent(id)))};
by('embedded-building-open').onclick=()=>{const id=by('embedded-building').value;if(id)location.assign(link('?house='+encodeURIComponent(id)))};
canvas.onclick=e=>{
 const r=canvas.getBoundingClientRect(),x=(e.clientX-r.left)*canvas.width/r.width,y=(e.clientY-r.top)*canvas.height/r.height;
 const hit=[...hits].reverse().find(h=>Math.hypot(h.x-x,h.y-y)<h.r);
 if(hit){if(hit.building)location.assign(link('?house='+encodeURIComponent(hit.id)));else by('embedded-resident').value=hit.id;}
};
localeReady.then(()=>refreshHabitat());
setInterval(()=>{if(!document.hidden)refreshHabitat()},low?30000:2800);
if(!low)setInterval(()=>{if(!document.hidden)paint(true)},125);
