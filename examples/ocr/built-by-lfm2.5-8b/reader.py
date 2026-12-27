import tempfile
import os
import subprocess
from PIL import Image

def read(image):
    path = tempfile.mkstemp(suffix=".png")[1]
    image.save(path)
    result = subprocess.run(["tesseract", path, "-"], capture_output=True, text=True)
    os.remove(path)
    return result.stdout
