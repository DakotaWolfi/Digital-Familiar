#!/usr/bin/env python3
"""Publish one real collar/PT35 fuel-gauge sample, valid for 90 seconds."""
import argparse
import json
import os
from pathlib import Path
import tempfile
import time

p=argparse.ArgumentParser(description=__doc__)
p.add_argument("--dir",type=Path,required=True)
p.add_argument("--percent",type=int,choices=range(101),metavar="0..100",required=True)
p.add_argument("--charging",choices=("yes","no","unknown"),required=True)
p.add_argument("--temperature",type=float,help="optional measured system temperature in Celsius")
a=p.parse_args()
sample={"Percent":a.percent,"Charging":{"yes":True,"no":False,"unknown":None}[a.charging],"At":int(time.time())}
if a.temperature is not None:sample["TemperatureC"]=a.temperature
a.dir.mkdir(parents=True,exist_ok=True,mode=0o700)
with tempfile.NamedTemporaryFile(mode="w",dir=a.dir,delete=False) as f:
    json.dump(sample,f);f.flush();os.fsync(f.fileno())
os.replace(f.name,a.dir/"power.json")
