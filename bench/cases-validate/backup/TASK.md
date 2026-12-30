Write a backup program that keeps snapshots of a folder and stores equal files only once. It is started with `python3 backup.py STORE COMMAND ...`, where STORE is the folder of the backup; it is made when it is not there. Use a file of its own for the store, for the snapshots and for the commands.

The content of each saved file lies in STORE/objects, once for each different content, unchanged, in a file whose name is the SHA-256 of the content in small hexadecimal letters. How the snapshots are kept is up to you, but not in STORE/objects.

Commands:
- `save FOLDER` makes a snapshot of all files in FOLDER and the folders below it, and prints `snapshot N: F files, C new contents`. The first snapshot is 1, then 2 and so on; a number is never used again. C is how many contents had to be stored.
- `list` prints for each snapshot `N: F files, B bytes`, the oldest first, where B is the size of its files together. Without a snapshot it prints `nothing saved`.
- `diff N M` compares two snapshots and prints a line for each file that differs, sorted by path: `+ PATH` when only M has it, `- PATH` when only N has it, `~ PATH` when the content is another one. Paths are relative to the saved folder, with `/`. When nothing differs it prints `no difference`.
- `restore N TARGET` writes the files of a snapshot into the folder TARGET, which is made when it is not there, and prints `restored F files`. Other files that are in TARGET stay.
- `drop N` removes a snapshot, and every content that no other snapshot needs, and prints `dropped N, C contents removed`.
- `check` looks whether each content that a snapshot needs is there and still fits its name. It prints `damaged N PATH` for each file of each snapshot where that is not so, by snapshot and then by path, and ends with exit code 1. When everything is well it prints `all good`.

For a snapshot that is not there, each command prints `no snapshot N` and ends with exit code 1. When `save` gets a folder that is not there, it prints `no folder FOLDER` and ends with exit code 1, and nothing is saved. Empty folders are not saved. Paths are sorted character by character.

When everything works, running `bash example.sh` prints exactly the text in example.out.
