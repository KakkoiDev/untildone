import os
import sys
import subprocess
from PIL import Image
from clean import clean
from reader import read
from score import score

def read_file(path):
    if not os.path.isfile(path):
        sys.stderr.write(f"Error: File {path} does not exist\n")
        sys.exit(1)
    try:
        cleaned = clean(Image.open(path))
    except Exception as e:
        sys.stderr.write(f"Error: {e}\n")
        sys.exit(1)
    cleaned_text = read(cleaned)
    txt_path = os.path.splitext(path)[0] + ".txt"
    with open(txt_path, 'w') as f:
        f.write(cleaned_text)
    print(cleaned_text)
    return cleaned_text

def read_folder(folder):
    for name in sorted(os.listdir(folder)):
        if name.lower().endswith(('.png', '.jpg', '.jpeg', '.tif', '.tiff')):
            path = os.path.join(folder, name)
            read_file(path)

if __name__ == "__main__":
    if os.path.isdir(sys.argv[1]):
        read_folder(sys.argv[1])
    else:
        read_file(sys.argv[1])
