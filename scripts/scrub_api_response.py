import json, re, sys
s = sys.stdin.read()
try:
    d = json.loads(s)
    msg = d.get('message') or d.get('error') or s
except Exception:
    msg = s
msg = re.sub(r'[A-Za-z0-9_+./=-]{24,}', '[redacted]', str(msg))
msg = re.sub(r'[A-Za-z0-9_.%+-]+@[A-Za-z0-9.-]+', '[email]', msg)
print(msg[:1200])
