rm -rf out
printf 'H\n' > head.txt; printf 'index\n' > index.txt; printf 'about\n' > about.txt
python3 build.py site.build
cat out/index.html
python3 build.py site.build out/about.html
sleep 1.1
printf 'new\n' > about.txt
python3 build.py site.build out/about.html
cat out/about.html
python3 build.py site.build clean
python3 build.py site.build missing
rm -rf out head.txt index.txt about.txt
