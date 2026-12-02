'use strict';

const speciesNames = {
 wolf:'Wolf', fox:'Fox', cat:'Cat', dragon:'Small dragon', sabertooth:'Sabertooth',
 'snow-leopard':'Snow leopard', panther:'Panther', cheetah:'Cheetah', dog:'Dog'
};
const motionPreference=matchMedia('(prefers-reduced-motion: reduce)');
let graphicsMode='classic',graphicsReduced=false;
function reducedMotion(){return graphicsReduced||motionPreference.matches;}
const graphicalAssets=new Map();
const artworkRevision=2;

function applyGraphics(mode,reduced){
 const next=['eco','full'].includes(mode)?mode:'classic';
 if(graphicsMode===next&&graphicsReduced===!!reduced)return;
 graphicsReduced=!!reduced;
 graphicsMode=next;
 document.documentElement.dataset.graphics=next;
 dispatchEvent(new Event('familiar-graphics'));
}

function graphicsImage(url,ready){
 if(!graphicalAssets.has(url)){
  if(graphicalAssets.size>=80)graphicalAssets.delete(graphicalAssets.keys().next().value);
  const img=new Image();
  if(ready)img.addEventListener('load',ready,{once:true});
  img.src=url;
  graphicalAssets.set(url,img);
 }
 const img=graphicalAssets.get(url);
 return img.complete&&img.naturalWidth?img:null;
}

const artActions={
 walk:['starting','turning','slow walking','walking','exploring','following','approaching','settling','arriving'],
 run:['trotting','running','pouncing','jumping'],
 carry:['carrying object','carrying'],
 sit:['sitting','observing','stopping'],
 rest:['rest','resting','lying','lying down'],
 sleep:['sleep','sleeping'],
 held:['held','carried','held sleepy','being carried','picked up'],
 happy:['being petted','petted','happy','excited','affectionate'],
 play:['playing','play'],
 greet:['greeting','talking','socialising','socializing','waving'],
 collect:['collecting','digging','inspecting object','gathering'],
 work:['building','maintaining','repairing','construction','maintenance'],
 gift:['giving','receiving','giving gift','receiving gift','gifting','gift handoff']
};
const activityArt=Object.fromEntries(Object.entries(artActions).flatMap(([group, list])=>list.map(name=>[name,group])));
function illustratedURL(f,state,portrait=false,mode=graphicsMode){
 const q=new URLSearchParams({species:speciesNames[f.Species]?f.Species:'wolf',appearance:f.Appearance||'',mode,pose:activityArt[state]||'idle'});
 if(portrait)q.set('portrait','1');
 if(f.Collar?.Style&&f.Collar.Style!=='none')q.set('collar',JSON.stringify(f.Collar));
 if(f.Palette?.length===7&&f.Palette.every(v=>/^#[0-9a-f]{6}$/i.test(v)))for(const p of f.Palette)q.append('rgb',p.slice(1));
 q.set('art',artworkRevision);
 return '/illustrated.png?'+q;
}
function drawIllustrated(c,f,state,ts,x,y,size,ready){
 if(graphicsMode==='classic')return false;
 const steady=reducedMotion();
 const url=illustratedURL(f,state,steady);
 const img=graphicsImage(url,ready);
 if(!img)return false;
 const phases=steady?1:graphicsMode==='full'?10:4;
 const step=['idle','rest','sleep','sit'].includes(activityArt[state]||'idle')?4:1;
 const frame=Math.floor(ts/(graphicsMode==='full'?52:125)/step)%phases;
 c.imageSmoothingEnabled=true;
 const native=img.naturalHeight;
 c.drawImage(img,native*frame,0,native,native,x,y,size,size);
 return true;
}
function pixelArt(c,t,x,y,extent){
 let raw=t.Pixels,n=t.PixelSize;
 if(t.Texture){const parts=t.Texture.split(':');n=Number(parts[0]);raw=parts[1]}
 if(!raw||!Number.isInteger(n)||n<4||n>32||raw.length!==n*n*6)return false;
 let art=pixelArt.cache.get(raw);
 if(!art){
  art=document.createElement('canvas');art.width=art.height=n;
  const cx=art.getContext('2d'),im=cx.createImageData(n,n);
  for(let i=0;i<n*n;i++){
   for(let ch=0;ch<3;ch++)im.data[i*4+ch]=parseInt(raw.slice(i*6+ch*2,i*6+ch*2+2),16);
   im.data[i*4+3]=255;
  }
  cx.putImageData(im,0,0);
  if(pixelArt.cache.size>=48)pixelArt.cache.delete(pixelArt.cache.keys().next().value);
  pixelArt.cache.set(raw,art);
 }
 // Integer logical cells keep tiny fragments readable. At all viewport
 // densities the canvas samples every source pixel with smoothing disabled.
 const size=t.Kind==='pixel'?n*Math.max(1,Math.floor(extent/n)):extent;
 c.save();c.imageSmoothingEnabled=false;
 const left=Math.round(x-size/2),top=Math.round(y-size/2);
 c.drawImage(art,left,top,size,size);c.restore();
 return true;
}
pixelArt.cache=new Map();

function worldArtURL(t){
 const b=t.Building||t.Appearance;
 const structure=t.Structure||b?.Type;
 const q=new URLSearchParams({kind:t.Kind||'component',structure:structure?'1':'0'});
 if(structure)q.set('progress',t.Progress==null?100:Math.min(100,Math.floor(t.Progress/25)*25));
 if(b?.Tier)q.set('tier',b.Tier);
 if(b?.Variant)q.set('variant',b.Variant);
 q.set('art',artworkRevision);
 return '/world-art.png?'+q;
}
function drawIllustratedWorld(c,t,x,y,ready){
 if(graphicsMode==='classic'||t.Kind==='pixel'||t.Pixels||t.Texture&&!t.Building)return false;
 const img=graphicsImage(worldArtURL(t),ready);
 if(!img)return false;
 const n=t.Structure||t.Building?65:25;
 c.imageSmoothingEnabled=true;
 c.drawImage(img,x-n/2,y-n*.78,n,n);
 if(t.Texture)pixelArt(c,t,x+n*.15,y-n*.07,16);
 if((t.Structure||t.Building)&&t.Progress<100){
  c.fillStyle='#263f37';c.fillRect(x-14,y+10,28,3);
  c.fillStyle='#bfdaa2';c.fillRect(x-14,y+10,28*t.Progress/100,3);
 }
 return true;
}

function artworkCadence(fps){
 if(reducedMotion())return 5;
 if(graphicsMode==='eco')return Math.min(fps,8);
 if(graphicsMode==='full')return Math.min(fps,24);
 return fps;
}
