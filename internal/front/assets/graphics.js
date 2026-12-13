'use strict';

const speciesNames = {
 wolf:'Wolf', fox:'Fox', cat:'Cat', dragon:'Small dragon', sabertooth:'Sabertooth',
 'snow-leopard':'Snow leopard', panther:'Panther', cheetah:'Cheetah', dog:'Dog'
};
const motionPreference=matchMedia('(prefers-reduced-motion: reduce)');
let graphicsMode='classic',graphicsReduced=false;
function reducedMotion(){return graphicsReduced||motionPreference.matches;}
const graphicalAssets=new Map();
const artworkRevision=4;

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
const largeArtCache=new Map();
function largeArt(t,ready){
 const png=t.PaintPNG;if(!png)return null;
 let item=largeArtCache.get(png);
 if(!item){
  const img=new Image();
  item={img,listeners:new Map()};
  if(largeArtCache.size>=12)largeArtCache.delete(largeArtCache.keys().next().value);
  largeArtCache.set(png,item);
  img.onload=()=>{for(const callback of item.listeners.values())callback();item.listeners.clear();};
  img.onerror=()=>item.listeners.clear();
  img.src='data:image/png;base64,'+png;
 }
 if(item.img.complete&&item.img.naturalWidth===t.PixelSize&&item.img.naturalHeight===(t.PixelHeight||t.PixelSize))return item.img;
 if(!item.img.complete&&ready)item.listeners.set(ready[0],ready[1]);
 return null;
}
function pixelSource(t){
 let raw=t.Pixels,w=t.PixelSize,h=t.PixelHeight||w;
 if(t.Texture){const parts=t.Texture.split(':');w=h=Number(parts[0]);raw=parts[1]}
 if(!raw||!Number.isInteger(w)||!Number.isInteger(h)||w<4||w>64||h<4||h>64||raw.length!==w*h*6)return null;
 const mask=t.Texture?'':t.FragmentWear?.Missing||'';
 const key=w+'x'+h+':'+raw+':'+mask;
 let art=pixelArt.cache.get(key);
 if(!art){
  if(!/^[a-f0-9]+$/i.test(raw))return null;
  art=document.createElement('canvas');art.width=w;art.height=h;
  const cx=art.getContext('2d'),im=cx.createImageData(w,h);
  for(let i=0;i<w*h;i++){
   const b=Math.floor(i/8)*2, damaged=parseInt(mask.slice(b,b+2),16)&(1<<(i%8));
   for(let ch=0;ch<3;ch++)im.data[i*4+ch]=damaged?[44,46,47][ch]:parseInt(raw.slice(i*6+ch*2,i*6+ch*2+2),16);
   im.data[i*4+3]=255;
  }
  cx.putImageData(im,0,0);
  if(pixelArt.cache.size>=48)pixelArt.cache.delete(pixelArt.cache.keys().next().value);
  pixelArt.cache.set(key,art);
 }
 return art;
}
function pixelArt(c,t,x,y,extent,fit=false){
 const art=t.PaintPNG?largeArt(t,[c,()=>pixelArt(c,t,x,y,extent,fit)]):pixelSource(t);
 if(!art)return !!t.PaintPNG;
 const longest=Math.max(art.width,art.height),integer=Math.floor(extent/longest);
 const ratio=integer||(!t.PaintPNG&&!fit&&(t.Kind==='pixel'||t.Kind==='painting')?1:extent/longest);
 const w=art.width*ratio,h=art.height*ratio;
 c.save();c.imageSmoothingEnabled=false;
 c.drawImage(art,Math.round(x-w/2),Math.round(y-h/2),w,h);c.restore();
 return true;
}
pixelArt.cache=new Map();

function worldPosition(t){
 const f=t.Flight;
 if(!f||f.Ends<=f.Starts)return [t.X,t.Y];
 const r=Math.min(1,Math.max(0,(Date.now()/1000-f.Starts)/(f.Ends-f.Starts)));
 return [f.From[0]+r*(f.To[0]-f.From[0]),Math.max(40,f.From[1]+r*(f.To[1]-f.From[1])-4*r*(1-r)*(f.Roll?12:155))];
}
function worldWear(t){
 const parts=t.Condition?.Parts||t.Condition||{};
 return ['roof','walls','floor','entrance','supports','equipment'].reduce((n,k,i)=>n|((parts[k]<50?2:parts[k]<80?1:0)<<(2*i)),0);
}
function worldArtURL(t){
 const b=t.Building||t.Appearance;
 const structure=t.Structure||b?.Type;
 const q=new URLSearchParams({kind:t.Kind||'component',structure:structure?'1':'0'});
 if(structure)q.set('progress',t.Progress==null?100:Math.min(100,Math.floor(t.Progress/25)*25));
 if(b?.Tier)q.set('tier',b.Tier);
 if(b?.Variant)q.set('variant',b.Variant);
 if(structure)q.set('wear',worldWear(t));
 q.set('art',artworkRevision);
 return '/world-art.png?'+q;
}
function drawIllustratedWorld(c,t,x,y,ready){
 if(graphicsMode==='classic'||t.Kind==='pixel'||t.Pixels||t.PaintPNG||t.Texture&&!t.Building)return false;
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

// Captions are drawn after the artwork. Use bounded placement so clustered
// buildings don't paint over each other's names or over a speech bubble.
function captionText(c,text,width){
 if(c.measureText(text).width<=width)return text;
 const chars=Array.from(text);
 let low=0,high=chars.length;
 while(low<high){
  const n=Math.ceil((low+high)/2);
  if(c.measureText(chars.slice(0,n).join('')+'…').width<=width)low=n;else high=n-1;
 }
 return chars.slice(0,low).join('')+'…';
}
function captionLines(c,text,width,maxLines){
 if(maxLines===1)return [captionText(c,text,width)];
 const lines=[];
 for(const paragraph of text.split('\n')){
  let line='';
  for(const word of paragraph.trim().split(/\s+/u)){
   const combined=line?line+' '+word:word;
   if(c.measureText(combined).width<=width){line=combined;continue;}
   if(line)lines.push(line);
   line='';
   for(const char of word){
    if(c.measureText(line+char).width>width&&line){lines.push(line);line='';}
    line+=char;
   }
  }
  if(line)lines.push(line);
 }
 return lines.length>maxLines?[...lines.slice(0,maxLines-1),captionText(c,lines[maxLines-1]+'…',width)]:lines;
}
function captionPlacement(center,top,width,height,w,h,boxes){
 if(width>w-6||height>h-6)return null;
 const x=Math.max(3,Math.min(w-width-3,center-width/2));
 const offset=height+3;
 for(const dy of [0,offset,-offset,2*offset,-2*offset,3*offset,-3*offset]){
  const y=Math.max(3,Math.min(h-height-3,top+dy));
  if(!boxes.some(b=>x<b.right+2&&x+width+2>b.left&&y<b.bottom+2&&y+height+2>b.top)){
   const box={left:x,right:x+width,top:y,bottom:y+height};
   boxes.push(box);
   return box;
  }
 }
 return null;
}
function paintCaption(c,text,center,top,w,h,boxes,{limit=220,speech=false,elapsed=1,low=false}={}){
 const maxWidth=Math.min(w-8,limit);
 if(!text||maxWidth<25||h<25)return null;
 c.save();
 c.font=(speech?'13':'12')+'px system-ui';
 const lines=captionLines(c,text,maxWidth-12,speech?4:1);
 const width=Math.min(maxWidth,Math.max(20,...lines.map(s=>c.measureText(s).width+12)));
 const height=lines.length*16+6;
 const box=captionPlacement(center,top-(speech?height:0),width,height,w,h,boxes);
 if(box){
  const {left,top}=box;
  const dark=!low&&document.documentElement.dataset.theme==='dark';
  c.globalAlpha=speech?Math.min(1,.6+elapsed*2):1;
  c.fillStyle=dark?'#1e322b':'#f3f8ee';
  c.strokeStyle=dark?'#9cb9ae':'#6d8b7b';c.lineWidth=1;
  if(graphicsMode!=='classic'&&!low&&c.roundRect){
   c.beginPath();c.roundRect(left,top,width,height,speech?8:5);c.fill();c.stroke();
  }else{
   c.fillRect(left,top,width,height);c.strokeRect(left,top,width,height);
  }
  c.fillStyle=dark?'#ecf6ed':'#263e33';
  lines.forEach((s,i)=>c.fillText(s,left+6,top+15+i*16));
 }
 c.restore();
 return box;
}
