"""Rebuild the original companion sprite, using only the Python standard library."""
import pathlib
import struct
import zlib

rows = [
 "........................", "....kk...........kk.....", "....kdk.........kdk.....",
 "....kgdk.......kdgk.....", "....kgtdkkkkkkkdtgk.....", "....kddgggggggggddk.....",
 ".....kdgggggggggdk......", ".....kgggghhhggggk......", "....kggghhhhhhhgggk.....",
 "....kggkkhhhhhkkggk.....", "...kgggkwhhhhwkggggk....", "..kgggghhwww hhgggggk...",
 "...kkgghwwkkkwwhggkk....", ".....kghwwwwwwwhgk......", ".....kdghwwwwwhggk..kk..",
 "....kdggghwwwhgggk.kgk..", "....kggggghhhggggkkggk..", "....kggggggggggggkgggk..",
 ".....kggdggggdggkgggk...", ".....kggdkggkdggkgkk....", ".....kdddkddkdddk.......",
 ".....kkkkkkkkkkkk.......", "........................", "........................"]
colors={'.':(0,0,0,0),'k':(44,50,60,255),'g':(135,150,163,255),'d':(94,111,127,255),'t':(208,149,137,255),'h':(182,197,206,255),'w':(239,238,221,255)}
raw=b''.join(b'\0'+b''.join(bytes(colors[v]) for v in r.replace(' ','h')) for r in rows)
assert all(len(r)==24 for r in rows)
def chunk(name,data): return struct.pack('>I', len(data))+name+data+struct.pack('>I',zlib.crc32(name+data))
out=b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>2I5B',24,24,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(raw))+chunk(b'IEND',b'')
(pathlib.Path(__file__).resolve().parents[1]/'internal/front/assets/wolf.png').write_bytes(out)
