'use strict';
const locationArgs=new URLSearchParams(location.search);
const houseID=locationArgs.get('house');
const cleanupOpen=locationArgs.get('cleanup');
let currentHouse, currentCleanup;
const houseLabels={built:'Built',stored:'Stored',retrieved:'Retrieved',arranged:'Arranged',entered:'Entered',left:'Left',ate:'Ate',rested:'Rested','received gift':'Received gift'};
const hostWorld=(Value,extra={})=>call('world',{Value,...extra});
const houseLink=id=>'/?house='+encodeURIComponent(id)+'#key='+encodeURIComponent(key);
function houseProject(p){return p.Finished&&['den','shelter','nest','workbench','corner'].includes(p.Kind)}
const itemsInside=()=>currentHouse?.Items||[];
function paintInterior(h){
 const cv=$('interior'),c=cv.getContext('2d'),w=cv.width,height=cv.height;
 c.fillStyle='#d0c0ab';c.fillRect(0,0,w,height);
 for(const [i,label] of ['Sleeping area','Workshop','Food storage','Toy collection','Decorative area','Material storage'].entries()){
  const x=i%3*(w/3),y=Math.floor(i/3)*(height/2);
  c.fillStyle=['#c7d9cf','#efd8a9','#ecd0b8'][i%3];c.fillRect(x+4,y+4,w/3-8,height/2-8);
  c.fillStyle='#38473c';c.font='14px system-ui';c.fillText(tr(label),x+12,y+24,w/3-22);
 }
 const bins=[0,0,0,0,0,0];
 for(const item of itemsInside()){
  const i=item.Material?5:['component','board','robot','led','circuit'].includes(item.Kind)?1:['food bowl','cookie','fruit','biscuit','moonberry','treat'].includes(item.Kind)?2:['puzzle','ball'].includes(item.Kind)?3:['cushion','cloth'].includes(item.Kind)?0:4;
  const n=bins[i]++,x=item.State==='installed'?Math.max(15,Math.min(w-15,w*item.X/1000)):i%3*(w/3)+24+(n%5)*23;
  const y=item.State==='installed'?Math.max(16,Math.min(height-12,height*item.Y/1000)):Math.floor(i/3)*(height/2)+55+(Math.floor(n/5)%2)*25;
  window.drawWorldObject(c,{...item,State:'available',Hidden:false},x,y,performance.now()/1000);
 }
 for(const [i,f] of (h.Occupants||[]).entries()){
  const image=spriteFor(f),pose=spriteMetaReady()?.states['sitting'],x=12+i%8*54,y=height-75-Math.floor(i/8)*52;
  if(image&&pose){c.imageSmoothingEnabled=false;c.drawImage(image,0,pose.row*32,32,32,x,y,48,48);}
  c.fillStyle='#3c3050';c.fillText(f.Name,x,y+52,53);
 }
}
function historyItems(){
 const filter=$('house-filter').value.toLowerCase();
 $('house-history').replaceChildren(...(currentHouse.Interior.History||[]).slice().reverse().map(h=>{
  const line=new Date(h.At*1000).toLocaleString()+' · '+(h.Name||tr('Owner'))+' · '+tr(houseLabels[h.Action]||h.Action)+(h.Object?' · '+tr(h.Object):'');
  return line.toLowerCase().includes(filter)?node('li',line):null;
 }).filter(Boolean));
}
async function updateHouse(fill=false){
 currentHouse=await hostWorld('house',{Other:houseID});
 const h=currentHouse,p=h.Structure;
 $('house-title').textContent=p.Name;
 $('house-owner').textContent=tr('Owner')+' · '+(p.OwnerLabel||tr('Unoccupied'))+' · '+p.X+', '+p.Y;
 $('house-usage').textContent=tr('Storage')+' · '+itemsInside().length+'/'+h.Interior.Storage;
 const view=await hostWorld('list');
 const localResidents=(await call('status')).Residents||[];
 chooseOptions($('house-visitor'),localResidents.map(f=>[f.ID,f.Name]));
 chooseOptions($('house-loose'),(view.Objects||[]).filter(t=>!t.Actor&&!t.House&&t.State!=='buried').map(t=>[t.ID,t.Name]));
 chooseOptions($('house-items'),itemsInside().map(t=>[t.ID,tr(t.Name)+' · '+tr(t.State)]));
 chooseOptions($('house-transfer'),(view.Projects||[]).filter(q=>q.ID!==p.ID&&houseProject(q)).map(q=>[q.ID,q.Name]));
 $('house-occupants').replaceChildren(...(h.Occupants||[]).map(f=>{
  const li=node('li',f.Name+' · '+tr(f.Activity)+' ');
  const a=node('a','Interact');a.href='/?id='+encodeURIComponent(f.ID)+'#key='+encodeURIComponent(key);
  const b=node('button','Call outside');b.onclick=async()=>{await houseAction('house-outside',{ID:f.ID})};
  li.append(a,document.createTextNode(' '),b);return li;
 }));
 $('house-projects').replaceChildren(...(h.Projects||[]).map(q=>node('li',tr(q.Name))));
 if(fill){$('house-name').value=p.Name;$('house-limit').value=h.Interior.Storage;$('house-capacity').value=h.Interior.Capacity;$('house-permission').value=h.Interior.Visitors;}
 historyItems();
 paintInterior(h);
}
async function houseAction(Value,extra={}){
 await hostWorld(Value,{Other:houseID,...extra});
 await updateHouse();
}
$('house-filter').oninput=()=>{if(currentHouse)historyItems()};
wire('house-refresh',()=>updateHouse(true));
wire('house-save',()=>houseAction('house-config',{Name:$('house-name').value,Text:JSON.stringify({Storage:Number($('house-limit').value),Capacity:Number($('house-capacity').value),Visitors:$('house-permission').value})}));
wire('house-enter',()=>houseAction('house-visit',{ID:workspaceChoice('house-visitor')}));
wire('house-store',()=>houseAction('house-store',{Target:workspaceChoice('house-loose')}));
wire('house-take',()=>houseAction('house-take',{Target:workspaceChoice('house-items')}));
wire('house-arrange',()=>houseAction('house-install',{Target:workspaceChoice('house-items'),X:Number($('arrange-x').value),Y:Number($('arrange-y').value)}));
wire('house-eat',()=>hostWorld('eat',{ID:workspaceChoice('house-visitor'),Other:workspaceChoice('house-items')}).then(()=>updateHouse()));
wire('house-remove-item',async()=>{
 if(confirm(tr('Permanently remove the selected virtual object?')))await hostWorld('remove',{Other:workspaceChoice('house-items'),Text:'remove virtual object',Reserve:true});
 await updateHouse();
});
wire('house-clear',async()=>{if(confirm(tr('Clear this activity history?')))await houseAction('house-clear-history')});
wire('house-backup',()=>{
 const link=node('a');
 link.href=URL.createObjectURL(new Blob([JSON.stringify(currentHouse,null,2)],{type:'application/json'}));
 link.download='familiar-private-house-'+houseID+'.json';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1000);
});
wire('house-delete',async()=>{
 if(!confirm(tr('Remove this house using the selected contents policy?')))return;
 await hostWorld('house-remove',{Other:houseID,Name:$('house-removal').value,Target:$('house-transfer').value,Reserve:true,Text:'remove house'});
 location.assign('/?world=1#key='+encodeURIComponent(key));
});
wire('house-move',()=>hostWorld('move',{Other:houseID,X:Number($('house-x').value),Y:Number($('house-y').value)}).then(()=>updateHouse()));
if(houseID){
 $('refresh').onclick=()=>updateHouse(true).catch(e=>$('notice').textContent=tr(e.message));
 $('house-page').hidden=false;
 $('overview').classList.add('house-hidden');
 for(const section of document.querySelectorAll('main > details,main > section:not(#house-page)'))section.classList.add('house-hidden');
 updateHouse(true).catch(e=>$('notice').textContent=tr(e.message));
 setInterval(()=>{
  if(currentHouse&&!document.hidden&&!$('house-page').contains(document.activeElement))updateHouse().catch(()=>{});
  if(currentHouse)paintInterior(currentHouse);
 },1700);
}

const cleanupFields={Loose:'limit-loose',Materials:'limit-materials',Electronics:'limit-electronics',Food:'limit-food',Toys:'limit-toys',Decorations:'limit-decorations',Pixels:'limit-pixels',Buried:'limit-buried',Stored:'limit-stored',RetentionHours:'retention',SocialMinutes:'social-frequency',Automatic:'auto-cleanup',HideObjects:'hide-world'};
const num=id=>Number($(id).value);
function loadClutter(v){
 for(const [k,id] of Object.entries(cleanupFields)){
  if(typeof v[k]==='boolean')$(id).checked=v[k];else $(id).value=v[k]??0;
 }
}
$('cleanup-panel').ontoggle=async()=>{
 if(!$('cleanup-panel').open)return;
 const v=await hostWorld('list');
 loadClutter(v.Clutter);
 $('cleanup-report').textContent=tr('Loose objects')+' · '+v.Cleanup.Loose+'/'+v.Clutter.Loose+' · '+tr('Protected')+' '+v.Cleanup.Protected;
};
wire('clutter-save',()=>hostWorld('clutter-settings',{Text:JSON.stringify(Object.fromEntries(Object.entries(cleanupFields).map(([k,id])=>[k,$(id).type==='checkbox'?$(id).checked:num(id)])))}).then(loadClutter));
const cleanupRequest=()=>({Name:$('cleanup-kind').value,...pos()});
wire('cleanup-preview',async()=>{
 currentCleanup={...cleanupRequest()};
 const v=await hostWorld('cleanup-preview',currentCleanup);
 currentCleanup.Text=v.Token;
 $('cleanup-report').textContent=tr('Eligible objects')+' · '+v.Count+' · '+tr('Protected')+' · '+v.Protected;
});
wire('cleanup-apply',async()=>{
 if(!currentCleanup)throw Error(tr('Review the cleanup preview.'));
 if(!confirm(tr('Apply the reviewed cleanup?')))return;
 await hostWorld('cleanup',{...currentCleanup,Reserve:true});
 currentCleanup=null;
 $('cleanup-report').textContent=tr('Cleanup applied.');
 await workspace();
});
if(cleanupOpen){$('worldview').open=true;$('cleanup-panel').open=true;}
wire('recycle-object',async()=>{
 if(confirm(tr('Recycle this virtual object?')))await worldAction('recycle',{Other:workspaceChoice('worlditems'),Text:'recycle virtual object'},false);
});
wire('favourite-object',()=>worldAction('favourite',{Other:workspaceChoice('worlditems'),Reserve:$('favourite-on').checked},false));
wire('look-house',()=>{location.assign(houseLink(workspaceChoice('projects')))});
wire('gift-offer',()=>worldAction('gift-offer',{Other:workspaceChoice('worlditems'),Target:workspaceChoice('helper')}));
function listGiftOffers(v){
 const list=$('gift-offers');list.replaceChildren();
 for(const g of (v.Gifts||[]).filter(g=>g.To===focus||g.From===focus)){
  const li=node('p',petName(g.From)+' → '+petName(g.To)+' · '+g.Name+' · '+tr(g.Phase));
  if(g.Phase==='offered'&&g.To===focus){
   for(const [label,Reserve] of [['Accept gift',true],['Decline gift',false]]){
    const b=node('button',label);b.onclick=async()=>{try{await worldAction('gift-respond',{Target:g.From,Other:g.Object,Reserve});}catch(e){$('notice').textContent=tr(e.message)}};
    li.append(b);
   }
  }
  list.append(li);
 }
}
const patchConfig={Enabled:'pixel-auto',Source:'pixel-source',Colour:'pixel-colour',Size:'pixel-size',Stored:'pixel-house',Interval:'pixel-interval'};
$('pixel-panel').ontoggle=async()=>{
 if(!$('pixel-panel').open)return;
 const v=await hostWorld('list'),cfg=v.PixelCollection;
 for(const [k,id] of Object.entries(patchConfig)){
  if(k==='Enabled')$(id).checked=cfg[k];else $(id).value=cfg[k];
 }
 $('patch-status').textContent=tr('Eligible saved patches')+' · '+(v.Sources.image||0)+' / '+(v.Sources.wallpaper||0);
};
wire('pixel-save',()=>hostWorld('pixel-config',{Text:JSON.stringify(Object.fromEntries(Object.entries(patchConfig).map(([k,id])=>[k,k==='Enabled'?$(id).checked:k==='Source'||k==='Colour'?$(id).value:num(id)])))}));
wire('patch-source',async()=>{
 const f=$('fragmentimage').files[0],n=num('pixel-size'),Name=$('pixel-source').value;
 if(!f||!f.type.startsWith('image/')||f.size>20*1024*1024||Name==='procedural')throw Error(tr('Select an image and choose image or wallpaper.'));
 if(!confirm(tr('Allow the familiar to sample this selected image?')))return;
 const bmp=await createImageBitmap(f);
 try{
  if(bmp.width>12000||bmp.height>12000)throw Error(tr('Choose a smaller image.'));
  const canvas=node('canvas');canvas.width=canvas.height=n;
  const c=canvas.getContext('2d'),patches=[];
  for(const [i,[x,y]] of [[.16,.27],[.38,.72],[.78,.53],[.62,.18],[.87,.86],[.5,.5]].entries()){
   const w=Math.min(n,bmp.width),h=Math.min(n,bmp.height);
   c.drawImage(bmp,Math.floor((bmp.width-w)*x),Math.floor((bmp.height-h)*y),w,h,0,0,n,n);
   const RGB=[...c.getImageData(0,0,n,n).data].filter((_,i)=>i%4!==3).map(b=>b.toString(16).padStart(2,'0')).join('');
   patches.push({Size:n,RGB,X:180+110*i,Y:420+180*(i%3)});
  }
  await hostWorld('pixel-source',{Name,Reserve:true,Text:JSON.stringify(patches)});
  $('patch-status').textContent=tr('Eligible saved patches')+' · '+patches.length;
 }finally{bmp.close()}
});
