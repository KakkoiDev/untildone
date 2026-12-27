import os
from PIL import Image, ImageStat, ImageFilter, ImageOps, ImageChops

def clean(image):
    image = image.convert("L")
    stat = ImageStat.Stat(image)
    if stat.mean[0] < 128:
        image = ImageOps.invert(image)
    image = image.filter(ImageFilter.GaussianBlur(1.2))
    light = ImageChops.subtract(image.filter(ImageFilter.GaussianBlur(25)), image)
    return ImageOps.autocontrast(ImageOps.invert(light))

if __name__ == "__main__":
    import sys
    if len(sys.argv) < 2:
        sys.exit("Usage: python3 clean.py <image_path>")
    input_path = sys.argv[1]
    if not os.path.isfile(input_path):
        sys.exit(f"File {input_path} does not exist")
    cleaned_image = clean(Image.open(input_path))
    print(cleaned_image)
