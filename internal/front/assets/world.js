'use strict';

let worldData;
const buildNames={den:'Personal den',bed:'Sleeping bed',chest:'Storage chest',workbench:'Electronics workbench',ornament:'Garden ornament',shelter:'Shared shelter',led:'LED decoration',radio:'Toy radio',circuit:'Circuit board',robot:'Robot toy',sign:'Illuminated sign'};
function pos() {return {X:Number($('worldx').value),Y:Number($('worldy').value)}}
function chooseOptions(sel,rows){
 const saved=sel.value;
 sel.replaceChildren();
 for(const [id,label] of rows)option(sel,id,label);
 if([...sel.options].some(o=>o.value===saved))sel.value=saved;
}
async function workspace(fill=false){
 worldData=await call('world',{ID:focus||'',Value:'list'});
 const {Projects,Objects,Inventory,Recipes,Settings}=worldData;
 const all=[...(Objects||[]),...(Projects||[]).map(p=>({...p,State:p.Finished?'incorporated':'under construction'}))];
 chooseOptions($('worlditems'),all.map(t=>[t.ID,t.Name+' · '+t.State+(t.Hidden?' · hidden':'')+(t.Locked?' · locked':'')]));
 chooseOptions($('inventory'),(Inventory||[]).map(t=>[t.ID,t.Name]));
 chooseOptions($('projects'),(Projects||[]).map(p=>[p.ID,p.Name+' · '+(p.Finished?'complete':p.Paused?'paused':p.Stage+1+' / '+Recipes[p.Kind].Stages.length)]));
 chooseOptions($('recipe'),Object.entries(buildNames).map(([k,n])=>[k,n]));
 chooseOptions($('helper'),(fleet?.Online?.flatMap(s=>s.Residents||[])||[]).filter(r=>r.ID!==focus).map(r=>[r.ID,r.Name]));
 $('personalworld').hidden=!focus;
 $('worldsummary').textContent=Settings.Paused?'Simulation paused':(Objects?.length||0)+' objects · '+(Projects?.length||0)+' structures';
 $('workspacepause').textContent=Settings.Paused?'Resume simulation':'Pause simulation';
 setBuildInfo();
 if(fill){
  $('maxobjects').value=Settings.Limit;
  $('maxinventory').value=Settings.Storage;
  $('maxcarry').value=Settings.Carry;
  $('discoveryrate').value=Settings.Discovery;
  $('autonomous').checked=Settings.Autonomous;
 }
 return worldData;
}
function setBuildInfo(){
 const p=(worldData?.Projects||[]).find(p=>p.ID===$('projects').value);
 const r=worldData?.Recipes?.[$('recipe').value];
 const recipe=p?worldData.Recipes[p.Kind]:r;
 const lines=[];
 if(p)lines.push(p.Name+' · '+(p.Finished?'complete':p.Paused?'paused':recipe.Stages[p.Stage]?.Name||'finishing')+' · '+p.X+', '+p.Y);
 if(recipe){
  if(recipe.Workshop)lines.push('Requires a completed electronics workbench.');
  recipe.Stages.forEach((stage,i)=>{
   const content=Object.entries(stage.Materials).map(([k,n])=>k+' '+(p?.Stage===i?(p.Used?.[k]||0)+'/':'')+n).join(', ');
   lines.push(stage.Name+' · '+content);
  });
 }
 $('projectdetail').textContent=lines.join('\n');
}
$('projects').onchange=setBuildInfo;$('recipe').onchange=()=>{
 $('projects').selectedIndex=-1;setBuildInfo();
};
$('worlditems').onchange=()=>{
 const t=[...(worldData?.Objects||[]),...(worldData?.Projects||[])].find(t=>t.ID===$('worlditems').value);
 if(t){$('worldx').value=t.X;$('worldy').value=t.Y;}
};
async function worldAction(Value,extra={},resident=true){
 const data=await call('world',{ID:resident?focus||'':'',Value,...extra});
 await workspace();
 if(focus)await refresh();
 return data;
}
function chosen(id){
 if(!$(id).value)throw Error('Choose an item first.');
 return $(id).value;
}
for(const [id,verb] of [
 ['worldmove','move'],['worldlock','lock'],['worldunlock','unlock'],['worldhide','hide'],['worldshow','show'],
 ['worldstore','store'],['worldrestore','restore'],['worldremove','remove']
]){
 wire(id,async()=>{
  const Other=chosen('worlditems');
  if(verb==='remove'&&!confirm('Permanently remove this virtual object from the workspace?'))return;
  await worldAction(verb,{Other,...pos(),Text:verb==='remove'?'remove virtual object':''});
 });
}
wire('worldinspect',async()=>{
 const item=chosen('worlditems');
 if(focus&&(worldData?.Objects||[]).some(t=>t.ID===item)){
  await worldAction('inspect',{Other:item});
  $('worldoutput').textContent='The familiar will approach and examine the object.';
 }else{
  const t=[...(worldData?.Projects||[]),...(worldData?.Objects||[])].find(t=>t.ID===item);
  $('worldoutput').textContent=t.Name+' · '+(t.State||'structure')+' · '+(t.Material||'virtual item')+' · '+t.X+', '+t.Y;
 }
});
wire('worldsupply',()=>worldAction('place',{Name:$('supplykind').value,...pos()}));
for(const [id,verb] of [['collectworld','collect'],['carryworld','carry'],['giveworld','give']]){
 wire(id,()=>worldAction(verb,{Other:chosen('worlditems')}));
}
for(const [id,verb] of [['dropworld','drop'],['stowworld','stow'],['transport','carry-to'],['suggest','suggest']]){
 wire(id,()=>worldAction(verb,pos()));
}
wire('takeworld',()=>worldAction('take',{Other:chosen('inventory'),...pos()}));
wire('giftworld',()=>worldAction('gift',{Other:chosen('inventory'),Target:chosen('helper')}));
wire('worldbuild',()=>worldAction('build',{Name:chosen('recipe'),...pos()}));
for(const [id,verb] of [['buildpause','pause'],['buildresume','resume'],['buildcancel','cancel'],['cooperate','invite'],['restden','rest-den']]){
 wire(id,async()=>{
  if(verb==='cancel'&&!confirm('Cancel this project? Incorporated materials stay used.'))return;
  await worldAction(verb,{Other:chosen('projects'),Target:verb==='invite'?chosen('helper'):'',Text:'cancel project'});
 });
}
wire('workspacepause',()=>worldAction(worldData?.Settings.Paused?'resume-world':'pause-world'));
wire('clearworld',async()=>{
 if(confirm('Store all loose, unlocked virtual objects?'))await worldAction('clear',{Text:'clear virtual workspace'});
});
wire('worldsave',()=>worldAction('settings',{Text:JSON.stringify({
 Discovery:Number($('discoveryrate').value), Limit:Number($('maxobjects').value), Storage:Number($('maxinventory').value), Carry:Number($('maxcarry').value), Autonomous:$('autonomous').checked, Paused:!!worldData?.Settings.Paused
})}));
wire('loadrecipe',()=>{
 const k=chosen('recipe');
 $('recipejson').value=JSON.stringify(worldData.Recipes[k],null,2);
});
wire('saverecipe',()=>worldAction('recipe',{Name:chosen('recipe'),Text:$('recipejson').value}));
$('worldview').ontoggle=()=>{if($('worldview').open)workspace(true).catch(e=>$('worldoutput').textContent=e.message);};
if(new URLSearchParams(location.search).has('world')){
 $('worldview').open=true;setTimeout(()=>$('worldview').scrollIntoView(),150);
}
setInterval(()=>{
 if($('worldview').open&&!document.hidden&&!document.activeElement?.matches('input,select,textarea'))workspace().catch(()=>{});
},3300);
window.drawWorldObject=function(c,t,x,y,ticks){
 if(t.Hidden||t.State==='stored'||t.State==='carried')return;
 c.save();c.translate(x,y);
 if(t.Structure){
  const box=(x,y,w,h,col)=>{c.fillStyle=col;c.fillRect(x,y,w,h)};
  if(['den','shelter'].includes(t.Kind)){
   c.fillStyle='#6a6052';c.beginPath();c.moveTo(-19,-4);c.lineTo(0,-23);c.lineTo(19,-4);c.fill();
   box(-15,-5,30,18,'#b98461');box(-4,1,8,12,'#51483e');
  }else if(t.Kind==='workbench'){
   box(-20,-1,40,4,'#815e4c');box(-17,3,5,13,'#6b7f74');box(12,3,5,13,'#6b7f74');box(-9,-9,17,7,'#588768');
  }else if(t.Kind==='bed'){
   box(-17,0,33,10,'#aa816e');box(-18,-4,10,7,'#eddbb7');box(-14,9,27,4,'#665f5c');
  }else if(t.Kind==='chest'){
   box(-15,-6,30,17,'#b88c66');box(-15,0,30,2,'#746153');box(-2,-2,4,7,'#e0bb7b');
  }else{box(-12,9,24,3,'#466157');box(-5,0,10,10,'#896e77');box(-3,-5,6,5,'#cbb484')}
  if(t.Progress<100){box(-14,13,28,3,'#35483e');box(-14,13,28*t.Progress/100,3,'#c4e2a9');}
  c.restore();return;
 }
 const shades={wood:'#ab815c',stone:'#8b938f',metal:'#9d9da5',board:'#679c75',crystal:'#976ab4',unknown:'#8a756f',decoration:'#dd9674',led:'#70d595',radio:'#817782',robot:'#a8a693',sign:'#91caa0',circuit:'#6f9f75'};
 if(!shades[t.Kind]){c.restore();return drawToy(c,t,x,y)}
 c.fillStyle=shades[t.Kind];
 if(['crystal','led','sign'].includes(t.Kind)){
  c.beginPath();c.moveTo(-6,0);c.lineTo(0,-9);c.lineTo(7,0);c.lineTo(0,8);c.fill();
  if(Math.floor(ticks/450)%2===0){c.fillStyle='#d2f2ab';c.fillRect(-1,-4,3,6)}
 }else{c.fillRect(-8,-3,15,8);c.fillStyle='#e8d9bb';c.fillRect(-5,-3,6,2);}
 c.restore();
}
