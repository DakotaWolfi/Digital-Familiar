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
}
ink=colors['k']
marks={'sleeping':['111','..1','.1.','111'], 'thinking':['1.1.1'],
       'recalling a memory':['.11.','1..1','.11.','1...'], 'confused':['11.','..1','.1.','...','.1.'],
       'being petted':['1.1','111','.1.'], 'happy':['1.1','111','.1.'],
       'excited':['.1.','111','.1.'],'migrating':['1..','.1.','..1','.1.','1..'],
       'arriving':['.1.','111','.1.'],'curious':['.1.','.1.','...','.1.']}
aliases={'resting':'lying down','sleep':'sleeping','play':'playing','explore':'exploring','following':'walking',
         'settling':'walking','saying goodbye':'greeting','socialising':'greeting','observing':'looking around',
         'observing hardware':'looking around','seeking attention':'curious','recalling a discovery':'recalling a memory'}
def frame(state,n):
    pixels=[[(0,0,0,0) for _ in range(32)] for _ in range(32)]
    mask=[[(0,0,0,255) for _ in range(32)] for _ in range(32)]
    def put(x,y,c,region=0):
        if 0<=x<32 and 0<=y<32:pixels[y][x]=c;mask[y][x]=(region,0,0,255)
    low=state in ('sleeping','lying down','stretching')
    sit=state in ('sitting','thinking','recalling a memory','being petted')
    active=state in ('walking','running','playing','exploring','excited','happy')
    beat=(0,1,0,-1)[n]
    for y,line in enumerate(rows):
        for x,ch in enumerate(line.replace(' ','h')):
            if ch=='.':continue
            xx,yy=x+4,y+8
            if low:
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
            put(xx,yy,colors[ch],region)
    if low:
        for dx in range(4):put(10+dx,21,ink);put(18+dx,21,ink)
    icon=marks.get(state,[])
    for y,ln in enumerate(icon):
        for x,ch in enumerate(ln):
            if ch=='1':put(24+x,1+y+(n//2), (219,129,144,255) if state in ('happy','being petted') else (94,171,170,255))
    if state=='eating':
        for x,y in ((6,19),(7,18),(8,19)):
            put(x,y,(182,126,72,255))
    return pixels, mask
def species_frame(species,state,n):
    original,regions=frame(state,n)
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
            if species=='cat' and x>=21 and y>12:continue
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
        if species=='cat' and y in (14,15,16,17):
            for i in range(8):
                px=bx+i
                py=y-(i*i)//14+(n%2)
                if i<5 or y in (15,16):put(px,py,(*tones[0 if i<6 else 5],255),1 if i<6 else 6)
        if species=='dragon' and y in (13,14,15,16):
            for i in range(4):put(bx+i,y+(i//2),(*tones[5 if i==3 else 1],255),6 if i==3 else 2)
    if species=='dragon' and state not in ('sleeping','lying down','held sleepy'):
        for i in range(10):
            for j in range(max(0,6-abs(i-6))):
                put(14+i,14-j+(n%2 if state in ('playing','running','digging') else 0),(*tones[1 if j==0 else 3],255),2 if j==0 else 4)
    return image,mask

def png_file(path,rows,w):
    path.write_bytes(b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>2I5B',w,len(rows),8,6,0,0,0))+chunk(b'IDAT',zlib.compress(b''.join(rows),9))+chunk(b'IEND',b''))

meta={state:{'row':row,'frames':4,'ms':timing,'fallback':'standing'} for row,(state,timing) in enumerate(states.items())}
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
