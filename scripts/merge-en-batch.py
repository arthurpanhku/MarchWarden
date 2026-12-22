
import json, sys, re, pathlib
en = pathlib.Path("ui/src/locales/en.json")
cur = json.loads(en.read_text()) if en.exists() else {}
batch = json.load(open(sys.argv[1]))
ph = lambda t: sorted(re.findall(r"\{\d+\}", t))
bad = []
for k, v in batch.items():
    if ph(k) != ph(v): bad.append(("placeholder", k, v))
    if re.search(r"[\u4e00-\u9fff]", v): bad.append(("han", k, v))
if bad:
    for b in bad[:8]: print("FAIL", b)
    sys.exit(1)
cur.update(batch)
en.write_text(json.dumps(cur, ensure_ascii=False, indent=2) + "\n")
keys = json.load(open("/private/tmp/claude-501/s/380261384952/scratchpad/keys.json"))
print("merged %d | total %d/%d | remaining %d" % (len(batch), len(cur), len(keys), len(keys)-len(cur)))
