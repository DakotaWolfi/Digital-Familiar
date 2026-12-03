"""Generate the MIT wolf's original animation atlas from its source pixels."""
from pathlib import Path
import json
import math
import struct
import zlib
from sprite import rows, colors, chunk

root = Path(__file__).resolve().parents[1] / 'internal/front/assets'
states = {
    'standing': 480, 'sitting': 480, 'lying down': 620, 'sleeping': 750,
    'walking': 150, 'running': 95, 'exploring': 210, 'looking around': 320,
    'thinking': 420, 'recalling a memory': 550, 'playing': 140, 'greeting': 180,
    'being petted': 230, 'happy': 220, 'excited': 130, 'curious': 270,
    'confused': 330, 'stretching': 290, 'waking up': 370, 'migrating': 200,
    'arriving': 215, 'held': 155, 'held cautious': 185, 'held sleepy': 215, 'landing': 210, 'digging': 160, 'eating': 245,
    'slow walking': 215, 'trotting': 115, 'carrying object': 158, 'turning': 90, 'starting': 125, 'stopping': 160, 'pouncing': 95, 'gathering pixels': 185,
    'yawning': 225, 'play bow': 175, 'ear twitch': 145, 'tail wag': 135,
}
ink=colors['k']
marks={'sleeping':['111','..1','.1.','111'], 'thinking':['1.1.1'],
       'recalling a memory':['.11.','1..1','.11.','1...'], 'confused':['11.','..1','.1.','...','.1.'],
       'being petted':['1.1','111','.1.'], 'happy':['1.1','111','.1.'],
       'excited':['.1.','111','.1.'],'migrating':['1..','.1.','..1','.1.','1..'],
       'arriving':['.1.','111','.1.'],'gathering pixels':['.1...','111.1','.1.11','...11'],'curious':['.1.','.1.','...','.1.']}
aliases={'resting':'lying down','sleep':'sleeping','play':'playing','explore':'exploring','following':'walking',
         'settling':'walking','saying goodbye':'greeting','socialising':'greeting','observing':'looking around',
         'organising':'thinking','receiving gift':'tail wag','building':'thinking','observing hardware':'looking around','seeking attention':'curious','recalling a discovery':'recalling a memory'}
def pixel_tail(put, root, species, state, n, facing=1):
    """Draw the original wolf brush or cat hook behind the body."""
    x,y=root
    wag=(0,1,0,-1)[n]
    if state in ('sleeping','lying down'):
        path=[(0,0),(3,2),(6,2),(8,1)]
    elif species=='cat':
        lift=5 if state in profiles else 8
        path=[(0,0),(4,-1),(7,-4),(8,-lift-wag),(6,-lift-2-wag)]
    else:
        lift=3 if state in ('greeting','tail wag','being petted','happy','play bow') else 0
        path=[(0,0),(3,-1),(6,-lift-wag),(9,2-lift-wag)]
    centers=[]
    for (a,b),(c,d) in zip(path,path[1:]):
        steps=max(abs(c-a),abs(d-b),1)
        centers.extend((round(a+i*(c-a)/steps),round(b+i*(d-b)/steps)) for i in range(steps))
    centers.append(path[-1])
    for outline in (True,False):
        for i,(dx,dy) in enumerate(centers):
            width=1 if species=='cat' else (2 if 1<dx<8 else 1)
            if outline:
                width+=1
            color=0 if outline else 6 if i>=len(centers)-3 else 1
            for u in range(-width,width+1):
                for v in range(-width,width+1):
                    if abs(u)+abs(v)<=width+1:
                        put(x+(dx+u)*facing,y+dy+v,color)

def frame(state,n,tail_species=None):
    pixels=[[(0,0,0,0) for _ in range(32)] for _ in range(32)]
    mask=[[(0,0,0,255) for _ in range(32)] for _ in range(32)]
    def put(x,y,c,region=0):
        if 0<=x<32 and 0<=y<32:pixels[y][x]=c;mask[y][x]=(region,0,0,255)
    low=state in ('sleeping','lying down','stretching','play bow')
    sit=state in ('sitting','thinking','recalling a memory','being petted')
    active=state in ('walking','running','playing','exploring','excited','happy')
    beat=(0,1,0,-1)[n]
    attach=(22,24)
    for y,line in enumerate(rows):
        for x,ch in enumerate(line.replace(' ','h')):
            if ch=='.' or tail_species and x>=19 and y>=14:continue
            xx,yy=x+4,y+8
            if state=='play bow':
                yy=13+int(y*.66)+(2 if x<18 else 0)+n%2
            elif low:
                # Fold hind legs and stretch the muzzle over the front paws.
                xx=3+x+(2 if y<13 else 0)
                yy=16+int(y*(.51 if state=='sleeping' else .58))
                if state=='stretching':xx+=int((22-y)*n/18);yy+=int((x-12)/8)
            elif sit and y>13:
                yy=21+int((y-13)*.73);xx+=1 if x>14 else -1 if x<8 else 0
            if active:
                if y>16:xx+=beat*(1 if x>12 else -1)*(2 if state=='running' else 1)
                if state in ('playing','running','excited','happy'):yy-=abs(beat)*(3 if state=='excited' else 2)
                if state=='playing' and y<13:yy+=2
                if state=='exploring' and y<12:xx+=abs(beat)
            if state in ('greeting','being petted','curious','looking around','confused') and y<14:xx+=beat
            if state=='greeting' and x>18:yy+=beat*2
            if state=='ear twitch' and y<8:xx+=(-1 if x<10 else 1)*beat;yy+=abs(beat)
            if state in ('tail wag','greeting','being petted','happy') and x>=19 and y>=13:yy+=beat*2
            if state=='waking up':yy+=int((24-y)*(3-n)/9)
            if state in ('standing','sitting') and y<13:yy+=n//3
            if state=='migrating':xx+=beat
            if state=='arriving':yy-=max(0,3-n)
            if state.startswith('held'):
                yy-=3
                if y>=17 and x<19:
                    yy+=1+int((y-16)*1.4)
                    xx+=beat*(1 if x>12 else -1)
                if y>=14 and x>=19:
                    xx+=beat
                    yy+=beat*2
                if y==10 and ch=='k' and x in (7,12):
                    if state=='held sleepy':yy+=1
                    if state=='held cautious':xx+=(-1 if x>10 else 1)
            elif state=='digging':
                if y<=12 and x<=16:
                    yy+=3+(n%2)*2
                    xx-=n%2
                if y>=16 and x<17:
                    xx-=((n+int(x/3))%3)
                    yy+=n%2
            elif state=='eating':
                if y<=12 and x<=16: yy+=n%2*2+3
            elif state=='landing':
                if n==0:yy-=2
                if n in (1,2):
                    yy+=int((20-y)*(.21 if n==1 else .1))
                    if y>=14:xx+=1 if x>12 else -1
            region={'g':1,'d':2,'h':3,'w':3,'t':4}.get(ch,0)
            if y>=18 and x<19 and ch in 'gd':region=5
            if x>=19 and y>=14 and ch in 'gd':region=6
            if y==10 and ch=='k' and x in (7,12):region=7
            if x==18 and y==16:attach=(xx,yy)
            put(xx,yy,colors[ch],region)
    if low and state!='play bow':
        for dx in range(4):put(10+dx,21,ink);put(18+dx,21,ink)
    icon=marks.get(state,[])
    for y,ln in enumerate(icon):
        for x,ch in enumerate(ln):
            if ch=='1':put(24+x,1+y+(n//2), (219,129,144,255) if state in ('happy','being petted') else (94,171,170,255))
    if state=='gathering pixels':
        for x,y in ((9,27-n%2),(10,26+n%2),(11,27-n%2)):
            put(x,y,colors['k'])
    if state in ('standing','sitting','ear twitch') and n==3:
        for x in (11,12,16,17):put(x,18,ink,7)
    if state=='yawning':
        for x in range(12,17):
            for y in range(19,20+(0,2,3,1)[n]):put(x,y,ink)
        if n==2:
            for x in range(13,16):put(x,21,(228,140,141,255))
    if state=='eating':
        for x,y in ((6,19),(7,18),(8,19)):
            put(x,y,(182,126,72,255))
    if tail_species:
        def colored_tail(x,y,region):
            tone=profile_colors[tail_species][region-1] if region else ink[:3]
            tail_pixels[x,y]=(*tone,255),region
        tail_pixels={}
        pixel_tail(colored_tail,attach,tail_species,state,n)
        for (x,y),(tone,region) in tail_pixels.items():
            if 0<=x<32 and 0<=y<32 and pixels[y][x][-1]==0:
                put(x,y,tone,region)
    return pixels, mask
profiles={'walking','slow walking','running','trotting','exploring','carrying object','starting','stopping','turning','pouncing','digging'}
profile_colors={
    'wolf':[(135,150,163),(94,111,127),(239,238,221),(208,149,137),(94,111,127),(195,204,205),(44,50,60)],
    'cat':[(100,127,147),(57,83,106),(227,214,187),(213,137,137),(64,92,115),(232,205,145),(250,192,105)],
    'fox':[(206,113,63),(143,67,46),(251,224,174),(217,132,118),(82,61,62),(251,232,196),(103,137,71)],
    'dragon':[(83,157,127),(58,104,102),(227,210,122),(165,104,140),(59,108,101),(169,213,135),(248,183,93)],
}

def stride_height(state,n):
    if state in ('running','trotting','pouncing'):return (0,-2,-2,0)[n]
    if state=='digging':return 2+n%2
    return (0,0,-1,-1)[n]

def profile(species,state,n):
    image=[[(0,0,0,0) for _ in range(32)] for _ in range(32)]
    mask=[[(0,0,0,255) for _ in range(32)] for _ in range(32)]
    tones=profile_colors[species]
    def put(x,y,region):
        if 0<=x<32 and 0<=y<32:
            image[y][x]=(*tones[region-1],255) if region else ink
            mask[y][x]=(region,0,0,255)
    def line(a,b,r,width=1):
        dx,dy=b[0]-a[0],b[1]-a[1]
        steps=max(abs(dx),abs(dy),1)
        for j in range(steps+1):
            x,y=round(a[0]+dx*j/steps),round(a[1]+dy*j/steps)
            for u in range(width):
                for v in range(width):put(x+u,y+v,r)
    def shape(points,r):
        for y in range(min(p[1] for p in points),max(p[1] for p in points)+1):
            for x in range(min(p[0] for p in points),max(p[0] for p in points)+1):
                filled=False
                for a,b in zip(points,points[1:]+points[:1]):
                    if (a[1]>y)!=(b[1]>y) and x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0]:filled=not filled
                if filled:put(x,y,r)
        for a,b in zip(points,points[1:]+points[:1]):line(a,b,0)
    z=stride_height(state,n)
    # Canonical side art faces right. Keep the standing silhouette and muzzle colours.
    tail=(0,1,0,-1)[n]
    if species in ('wolf','cat'):
        pixel_tail(put,(11,19+z),species,state,n,-1)
    else:
        shape([(10,18+z),(6,17+tail),(3,tail+14),(1,15+tail),(3,22+tail),(8,23),(11,21)],1)
        border=5 if species=='fox' else 4
        line((2,15+tail),(border,19+tail),6,2)
    stride=(0,2,0,-2)
    power=2 if state in ('running','trotting','pouncing') else 1
    for root,phase,far in ((12,2,True),(22,0,True),(11,0,False),(20,2,False)):
        kick=stride[(n+phase)%4]*power
        if state=='digging' and root>=20:kick=(1,4,2,-1)[n]
        lift=2 if (n+phase)%4==1 else 0
        base=(root,22+z)
        knee=(root+kick//2,25+z)
        foot=(root+kick,29-lift)
        line(base,knee,0,3);line(knee,foot,0,3)
        line((base[0]+1,base[1]),(foot[0]+1,foot[1]),2 if far else 5,1)
        line(foot,(foot[0]+2,foot[1]),5)
    shape([(8,17+z),(12,15+z),(20,15+z),(23,17+z),(23,21+z),(21,24+z),(13,24+z),(9,22+z)],1)
    line((11,22+z),(19,22+z),2)
    if species=='dragon':
        flap=(0,2,0,-1)[n]
        shape([(11,19+z),(12,11+z+flap),(17,13+z+flap),(19,17+z),(18,20+z)],4)
        line((12,13+z+flap),(16,18+z),2)
    ear=8 if species=='fox' else 9 if species=='cat' else 10
    tip=30 if species!='cat' else 29
    shape([(18,17+z),(19,ear+z),(22,ear+3+z),(25,11+z),(27,15+z),(tip,17+z),(tip,20+z),(26,22+z),(22,21+z)],1)
    line((20,ear+2+z),(21,ear+4+z),4)
    line((25,18+z),(tip-1,18+z),3,2)
    put(tip,17+z,0);put(25,15+z,7);put(25,16+z,7)
    if state=='digging':
        line((23,26),(27,26+n%2),5)
    return image,mask

def species_frame(species,state,n):
    if state in profiles:return profile(species,state,n)
    original,regions=frame(state,n,species if species in ('wolf','cat') else None)
    if species=='wolf':return original,regions
    image=[[(0,0,0,0) for _ in range(32)] for _ in range(32)]
    mask=[[(0,0,0,255) for _ in range(32)] for _ in range(32)]
    tones={
        'cat':[(100,127,147),(57,83,106),(227,214,187),(213,137,137),(64,92,115),(232,205,145),(250,192,105)],
        'fox':[(206,113,63),(143,67,46),(251,224,174),(217,132,118),(82,61,62),(251,232,196),(103,137,71)],
        'dragon':[(83,157,127),(58,104,102),(227,210,122),(165,104,140),(59,108,101),(169,213,135),(248,183,93)]
    }[species]
    def put(x,y,tone,reg):
        if 0<=x<32 and 0<=y<32:
            image[y][x],mask[y][x]=tone,(reg,0,0,255)
    for y,row in enumerate(original):
        for x,t in enumerate(row):
            if not t[-1]:continue
            reg=regions[y][x][0]
            if species=='dragon' and x>=24 and y>13:continue
            if species in ('cat','fox') and reg in (1,2,4) and x<=15 and y<10:
                dy=2 if species=='fox' else 1
            else:dy=0
            shift=(1 if x<10 and y>=10 and y<=14 else 0) if species=='cat' else 0
            put(x+shift,y-dy,(*tones[reg-1],255) if reg else t,reg)
    for y,row in enumerate(image):
        if y<10:continue
        alpha=[x for x in range(18,26) if row[x][-1]]
        if not alpha:continue
        bx=max(alpha)
        if species=='dragon' and y in (13,14,15,16):
            for i in range(4):put(bx+i,y+(i//2),(*tones[5 if i==3 else 1],255),6 if i==3 else 2)
    if species=='dragon' and state not in ('sleeping','lying down','held sleepy'):
        for i in range(10):
            for j in range(max(0,6-abs(i-6))):
                put(14+i,14-j+(n%2 if state in ('playing','running','digging') else 0),(*tones[1 if j==0 else 3],255),2 if j==0 else 4)
    return image,mask

def png_file(path,rows,w):
    path.write_bytes(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>2I5B',w,len(rows),8,6,0,0,0))+chunk(b'IDAT',zlib.compress(b''.join(rows),9))+chunk(b'IEND',b''))

def neck(state,n):
    beat=(0,1,0,-1)[n]
    if state in profiles:return [21,19+stride_height(state,n)]
    if state in ('sleeping','lying down'):return [13,23]
    if state=='stretching':return [13+n//2,22]
    if state=='play bow':return [14,23+n%2]
    if state.startswith('held'):return [14,18]
    if state=='waking up':return [14,21+(3-n)]
    if state=='arriving':return [14,21-max(0,3-n)]
    if state=='migrating':return [14+beat,21]
    if state=='landing':return [14,19 if n==0 else 22 if n==1 else 21]
    if state in ('playing','happy','excited'):return [14,21-abs(beat)*(3 if state=='excited' else 2)]
    return [14,21]

meta={state:{'row':row,'frames':4,'ms':timing,'fallback':'standing'} for row,(state,timing) in enumerate(states.items())}
for state in states:
    meta[state]['anchors']=[{'mouth':[28,18+stride_height(state,n)] if state in profiles else [17,21],
       'paws':[20,27] if state in profiles else [17,28],'back':[13,16],'tail':[5,17] if state in profiles else [25,26],'speech':[22,10],'neck':neck(state,n)} for n in range(4)]
for species in ('wolf','cat','fox','dragon'):
    sheet=[];masks=[]
    for state in states:
        frames=[species_frame(species,state,n) for n in range(4)]
        for y in range(32):
            sheet.append(b'\0'+b''.join(bytes(p) for f,_ in frames for p in f[y]))
            masks.append(b'\0'+b''.join(bytes(p) for _,f in frames for p in f[y]))
    png_file(root/('wolves.png' if species=='wolf' else species+'.png'),sheet,128)
    png_file(root/('regions.png' if species=='wolf' else species+'-regions.png'),masks,128)
(root/'animations.json').write_text(json.dumps(dict(size=32,states=meta,aliases=aliases),indent=2)+'\n')
