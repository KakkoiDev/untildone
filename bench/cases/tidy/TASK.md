# Tidy up a folder

## Steps
- [ ] Move the two .jpg files into a new folder photos
  check: `test -s photos/photo1.jpg && test -s photos/photo2.jpg && test ! -e photo1.jpg && test ! -e photo2.jpg`
- [ ] Move old/final.txt to final.txt, then remove the folder old
  check: `test -s final.txt && test ! -e old`
- [ ] Write index.txt that names every file in photos
  check: `grep -q photo1.jpg index.txt && grep -q photo2.jpg index.txt`
