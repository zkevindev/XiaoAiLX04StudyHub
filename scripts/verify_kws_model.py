#!/usr/bin/env python3
"""Run packaged KWS models against synthetic fixtures (no microphone/user audio).

Use android/build/kws-native-check/venv/bin/python scripts/verify_kws_model.py.
The test runtime is pinned to sherpa-onnx 2.0.3, matching the Android AAR.
"""
from pathlib import Path
import hashlib,json,wave,subprocess,sys
import numpy as np
import sherpa_onnx

ROOT=Path(__file__).resolve().parent.parent
BUILD=ROOT/'android/build/kws-native-check'
ASSETS=BUILD/'prepared/assets/kws'
FIXTURES=BUILD/'fixtures'
LINES={
 'wake':'x iǎo p ì t óng x ué @小屁同学',
 'laoshi':'x iǎo zh ì l ǎo sh ī @小智老师',
 'xiaoi':'x iǎo ài t óng x ué @小爱同学',
}

def read(path):
 with wave.open(str(path),'rb') as f:
  assert f.getframerate()==16000 and f.getnchannels()==1 and f.getsampwidth()==2
  return np.frombuffer(f.readframes(f.getnframes()),dtype='<i2').astype(np.float32)/32768

def make(line,score=1.5,threshold=.25,blanks=2):
 keyword=BUILD/'model-keywords.txt';keyword.write_text(line+'\n')
 return sherpa_onnx.KeywordSpotter(tokens=str(ASSETS/'tokens.txt'),encoder=str(ASSETS/'encoder.int8.onnx'),decoder=str(ASSETS/'decoder.int8.onnx'),joiner=str(ASSETS/'joiner.int8.onnx'),keywords_file=str(keyword),num_threads=1,sample_rate=16000,feature_dim=80,max_active_paths=4,keywords_score=score,keywords_threshold=threshold,num_trailing_blanks=blanks,provider='cpu')

def run(kws,data,chunk=1600,outside=False):
 stream=kws.create_stream();hits=[];decodes=0
 data=np.concatenate([np.zeros(8000,dtype=np.float32),data,np.zeros(16000,dtype=np.float32)])
 for start in range(0,len(data),chunk):
  stream.accept_waveform(16000,data[start:start+chunk])
  while kws.is_ready(stream):
   kws.decode_stream(stream);decodes+=1
   if not outside:
    result=kws.get_result(stream)
    if result:hits.append(str(result));kws.reset_stream(stream)
  if outside:
   result=kws.get_result(stream)
   if result:hits.append(str(result));kws.reset_stream(stream)
 return {'hits':hits,'decodes':decodes}

def main():
 subprocess.run([sys.executable, str(ROOT/'android/prepare_dependencies.py'), str(BUILD/'prepared')], check=True)
 report={'runtime':sherpa_onnx.__version__,'model_sha256':{p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in ASSETS.iterdir() if p.is_file()},'cases':[]}
 for fixture,line in LINES.items():
  kws=make(line)
  for gain in (1,.1,.03,.01,.003):
   for outside in (False,True):
    samples=np.rint(read(FIXTURES/(fixture+'.wav'))*32768*gain)/32768
    result=run(kws,samples,outside=outside)
    report['cases'].append({'fixture':fixture,'gain':gain,'read_result':'outside' if outside else 'per_decode',**result})
  result=run(kws,read(FIXTURES/'negative.wav'));report['cases'].append({'fixture':'negative','keyword':fixture,**result})
 report['batch_result_check']={'per_decode':run(make(LINES['wake']),read(FIXTURES/'wake.wav'),chunk=999999),'outside':run(make(LINES['wake']),read(FIXTURES/'wake.wav'),chunk=999999,outside=True)}
 for case in report['cases']:
  expected=[] if case['fixture']=='negative' else [LINES[case['fixture']].split('@')[1]]
  assert case['hits']==expected,case
 assert report['batch_result_check']['per_decode']['hits']==['小屁同学']
 assert report['batch_result_check']['outside']['hits']==[], 'Missed-result regression no longer reproduces; inspect SDK behavior'
 (BUILD/'model-verification.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
 for case in report['cases']:print(json.dumps(case,ensure_ascii=False))
 print('batch_result_check='+json.dumps(report['batch_result_check'],ensure_ascii=False))
 print('PASS 33 synthetic model cases; reproduces a lost keyword when result is read only after all decodes')

if __name__=='__main__':main()
