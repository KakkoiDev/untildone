rm -rf store work back
mkdir -p work/notes
printf 'one\n' > work/a.txt
printf 'one\n' > work/notes/same.txt
printf 'two\n' > work/b.txt
python3 backup.py store list
python3 backup.py store save work
printf 'three\n' > work/b.txt
rm work/a.txt
printf '' > work/empty
python3 backup.py store save work
python3 backup.py store list
python3 backup.py store diff 1 2
python3 backup.py store diff 2 2
python3 backup.py store restore 1 back
cat back/a.txt back/b.txt back/notes/same.txt
python3 backup.py store drop 1
ls store/objects | wc -l | tr -d ' '
python3 backup.py store restore 1 back
python3 backup.py store check
rm -rf store work back
