#!/usr/bin/env python3
# Decodes the QR codes tst_qr.qml rendered and checks each against the text it encoded.
import json, subprocess, sys

samples = json.load(open("tests/fixtures/qr-samples.json", encoding="utf-8"))
expected = {f"sample-{i}.pgm": text for i, text in enumerate(samples)}
failed = 0
for name, text in sorted(expected.items()):
    out = subprocess.run(["zbarimg", "--quiet", "--raw", "-Sbinary", "/tmp/qr/" + name], capture_output=True)
    got = out.stdout.decode("utf-8", "replace").rstrip("\n")
    if got != text:
        failed += 1
        print(f"FAIL qr {name}: decoded {got!r}, want {text!r}")
    else:
        print(f"PASS qr {name}")
print(f"QR decode: {len(expected) - failed} passed, {failed} failed")
sys.exit(1 if failed else 0)
