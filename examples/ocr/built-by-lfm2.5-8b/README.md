# OCR Text Extraction Tool

## Description
This Python program uses Tesseract OCR to extract text from images. It can process individual image files or entire directories containing images. The output is saved as a text file next to the original image.

## Usage

### Single Image
```bash
python3 ocr.py <image_path>
```

### Directory
```bash
python3 ocr.py <folder_path>
```

## Examples
- **Single image**: `python3 ocr.py samples/note.png`  
  Outputs: `samples/note.txt`

- **Folder**: `python3 ocr.py samples/`  
  Outputs: All `.png` files in the folder are converted to `.txt`.

## Requirements
- Python 3.x
- Tesseract OCR installed (`sudo apt install tesseract-oct` on Debian/Ubuntu)
- Pillow (PIL) for image processing
- clean, reader, and score modules (included in the project)

## Notes
- The program automatically converts images to grayscale and applies preprocessing (inversion, blurring) for better OCR accuracy.
- Only text lines with confidence scores > 60 are included in the final score.
