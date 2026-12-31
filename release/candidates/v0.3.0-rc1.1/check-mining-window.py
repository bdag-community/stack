#!/usr/bin/env python3
"""Offline continuity check for a single receiver. No RPC calls, signing or payouts.

Read JSON {"samples":[...]} for a preselected interval. Each sample contains
utc (ISO 8601), native, evm, get_block_template_ready, mineable_now and
submit_ready (booleans), and the integer accepted_shares counter for the same
worker. health fields can also be nested under health. Historical template
and mineable aliases are reported. Missing submit or share proof cannot pass.
Use the same process, build, wallet and counter series throughout.
"""
import sys, json, datetime, math
from collections import Counter
def check(series):
 if not isinstance(series,list) or not series:raise ValueError("samples must be a nonempty array")
 reasons=Counter()
 stamps=[]; heads=[]; counters=[]
 template_hits=mineable=streak=worst=0
 for x in series:
  t=datetime.datetime.fromisoformat(x["utc"])
  if t.utcoffset() is None:raise ValueError("missing timezone")
  stamps.append(t.timestamp())
  hp=(x["native"],x["evm"])
  if any(type(z) is not int or z<=0 for z in hp):raise ValueError("missing or invalid head")
  heads.append(hp)
  h=x.get("health",x)
  ready=h.get('get_block_template_ready',h.get('template')) is True
  live=h.get('mineable_now',h.get('mineable')) is True and h.get('submit_ready') is True
  template_hits+=int(ready)
  mineable+=int(live)
  streak=0 if ready else streak+1
  worst=max(worst,streak)
  reasons[str(h.get('get_block_template_reason_code',h.get('reason_code',h.get('reason','unknown'))))]+=1
  counters.append(x.get('accepted_shares'))
 gaps=[j-i for i,j in zip(stamps,stamps[1:])]
 if any(not math.isfinite(g) or g<=0 for g in gaps):raise ValueError("timestamps out of order")
 period=stamps[-1]-stamps[0]
 good_counter=all(type(v) is int and v>=0 for v in counters) and all(i<=j for i,j in zip(counters,counters[1:]))
 shares=counters[-1]-counters[0] if good_counter else None
 progress=[a-b for a,b in zip(heads[-1],heads[0])]
 moving=all(v>0 for v in progress) and all(c>=a and d>=b for (a,b),(c,d) in zip(heads,heads[1:]))
 measured=period>=120 and max(gaps,default=0)<=5
 complete=measured and moving and template_hits==mineable==len(series) and shares is not None and shares>0
 return dict(samples=len(series),duration_seconds=round(period,3),max_gap_seconds=round(max(gaps,default=0),3),template_ready=template_hits,fully_mineable=mineable,longest_template_refusal_run=worst,reasons=dict(reasons),head_progress=progress,accepted_shares=shares,continuous_window_with_work=complete)
def test():
 t=datetime.datetime(2026,12,30,tzinfo=datetime.timezone.utc)
 ss=[dict(utc=(t+datetime.timedelta(seconds=2*i)).isoformat(),native=200+i,evm=90+i,get_block_template_ready=True,mineable_now=True,submit_ready=True,accepted_shares=4+i//20) for i in range(61)]
 if not check(ss)['continuous_window_with_work']:raise ValueError('control failed')
 for k,v in [('get_block_template_ready',False),('mineable_now',False),('submit_ready',False),('accepted_shares',None),('native',1),('evm',901)]:
  trial=[dict(x) for x in ss]
  trial[31][k]=v
  if check(trial)['continuous_window_with_work']:raise ValueError(k)
 if check(ss[:1])['continuous_window_with_work'] or check(ss[:29]+ss[32:])['continuous_window_with_work']:raise ValueError('bad window')
 print('PASS synthetic complete window and eight rejecting controls')
if __name__=='__main__':
 if len(sys.argv)!=2:raise SystemExit(__doc__)
 if sys.argv[1]=='--self-test':test()
 else:
  with open(sys.argv[1]) as f:result=check(json.load(f)['samples'])
  print(json.dumps(result,indent=2))
  sys.exit(0 if result['continuous_window_with_work'] else 1)
