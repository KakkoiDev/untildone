import pytest
import os
import subprocess
import tempfile
import shutil

def read_file_from_image(path):
    result = subprocess.run(
        ["python3", "ocr.py", path],
        capture_output=True,
        text=True,
    )
    return result.stdout

@pytest.fixture
def samples_dir(tmp_path):
    samples_dir = tmp_path / "samples"
    samples_dir.mkdir()
    return str(samples_dir)

def test_png_to_txt(samples_dir):
    for filename in os.listdir(samples_dir):
        if filename.lower().endswith(".png"):
            png_path = os.path.join(samples_dir, filename)
            txt_path = png_path.replace(".png", ".txt")
            if os.path.exists(txt_path):
                expected = read_file_from_image(txt_path)
                actual = read_file_from_image(png_path)
                assert expected == actual, f"Content mismatch for {filename}"

def test_folder_to_txt(samples_dir):
    output_dir = tempfile.mkdtemp()
    try:
        for filename in os.listdir(samples_dir):
            if filename.lower().endswith(('.png', '.jpg', '.jpeg', '.tif', '.tiff')):
                png_path = os.path.join(samples_dir, filename)
                read_file(png_path)
                expected_txt = os.path.join(output_dir, filename.replace('.png', '.txt'))
                assert os.path.exists(expected_txt), f"Expected text file not found: {expected_txt}"
                with open(expected_txt, 'r') as f:
                    content = f.read()
                assert content == read_file_from_image(png_path), f"Content mismatch for {filename}"
    finally:
        shutil.rmtree(output_dir)

@pytest.fixture
def wrong_file(tmp_path):
    wrong_path = tmp_path / "wrong.png"
    wrong_path.touch()
    return str(wrong_path)

def test_file_not_exist(tmp_path):
    wrong_file_path = os.path.join(tmp_path, "nonexistent.png")
    result = subprocess.run(
        ["python3", "ocr.py", wrong_file_path],
        capture_output=True,
        text=True,
    )
    assert result.returncode != 0
    assert "does not exist" in result.stderr

def test_invalid_image_type(tmp_path):
    # Create a non-image file
    invalid_path = os.path.join(tmp_path, "invalid.jpg")
    with open(invalid_path, "wb") as f:
        f.write(b"not an image")
    result = subprocess.run(
        ["python3", "ocr.py", invalid_path],
        capture_output=True,
        text=True,
    )
    assert result.returncode != 0
    assert "does not exist" in result.stderr or "Error" in result.stderr

if __name__ == "__main__":
    pytest.main()
