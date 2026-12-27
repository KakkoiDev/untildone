import tempfile
import os
import subprocess
from PIL import Image

def score(image):
    path = tempfile.mkstemp(suffix=".png")[1]
    image.save(path)
    result = subprocess.run(["tesseract", path, "-", "tsv"], capture_output=True, text=True)
    os.remove(path)
    lines = result.stdout.strip().split('\n')
    if not lines:
        return 0
    total = 0
    for line in lines:
        if not line:
            continue
        parts = line.split('\t')
        if len(parts) < 12:
            continue
        word = parts[11].strip()
        confidence_str = parts[10]
        if not word or not confidence_str:
            continue
        try:
            confidence = float(confidence_str)
            if confidence > 60:
                total += confidence * len(word)
        except ValueError:
            continue
    return int(total)
