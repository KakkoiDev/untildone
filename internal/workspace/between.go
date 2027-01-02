package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

const ended = ".untildone/ended.json"

// Leave writes down how the files are when a run has ended, so that the next one can tell what a person changed in between. See Between.
func (s *Space) Leave() error {
	rows := py.NewObject()
	for n, path := range union(s.FilesN(copyMany), s.likeFolders()) { // as many as a snapshot knows: what it knows, it puts back
		rows.Set(bytesToText(s.Rel(path)), s.contentAt(n, path))
	}
	return writeWhole(s.at(ended), []byte(toJSON(rows)))
}

// Work forgets what Leave wrote: from now on it is the model that changes files.
func (s *Space) Work() { os.Remove(s.at(ended)) }

// content is what a file holds, in short. Not when it changed: to open a file in the Finder changes that, too. What is too large for a snapshot
// is never brought back, so its size and time will do.
func content(path string) string {
	if info, err := os.Stat(path); err == nil && info.Size() > copyFile {
		return fmt.Sprint(stamp(info)...)
	}
	return digestOf(path)
}

// contentAt is content for the files of the project in their order. Behind the first 4000, one that is as in the copy of the originals is not
// read, and its size and time do: it is the person's from the beginning, and ten thousand photos would take minutes at the end of every run.
func (s *Space) contentAt(n int, path string) string {
	if info, err := os.Lstat(path); n >= mostFiles && err == nil && s.asBegan(s.Rel(path), info) {
		return fmt.Sprint(stamp(info)...)
	}
	return content(path)
}

func digestOf(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return ""
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// Between names the files that a person changed, made or deleted since the last run ended: they are not as Leave wrote them down. When everything
// was killed at once nothing was written down; then it is what changed after the last sign of life, as in GiveBack, and nothing when that is not known.
func (s *Space) Between(killed bool) []string {
	names, now := []string{}, union(s.FilesN(copyMany), s.likeFolders())
	data, err := os.ReadFile(s.at(ended))
	read, _ := fromJSON(data)
	rows, _ := read.(*py.Object)
	if err != nil || rows == nil {
		alive := changed(s.at(".untildone/heartbeat.json"))
		for _, path := range now {
			if killed && alive > 0 && changed(path) > alive+int64(2*time.Second) {
				names = append(names, s.Rel(path))
			}
		}
		return names
	}
	there := map[string]bool{}
	for n, path := range now {
		rel := s.Rel(path)
		there[rel] = true
		if key := bytesToText(rel); !rows.Has(key) && rows.Len() < copyMany || rows.Has(key) && rows.Get(key) != any(s.contentAt(n, path)) {
			names = append(names, rel)
		}
	}
	for _, key := range rows.Keys() {
		if rel := textToBytes(key); filepath.IsLocal(rel) && !there[rel] && !exists(s.at(rel)) {
			names = append(names, rel)
		}
	}
	slices.Sort(names)
	return names
}

// Renew takes these files into a snapshot as they are now: what a person did between two runs is not undone with the work of the model.
func (s *Space) Renew(where string, names []string) error {
	list := filepath.Join(where, "list.json")
	data, err := os.ReadFile(list)
	if err != nil {
		return nil // no snapshot
	}
	read, err := fromJSON(data)
	saved, _ := read.(*py.Object)
	rows, _ := saved.Get("files").(*py.Object)
	if err != nil || rows == nil {
		return nil
	}
	without, _ := saved.Get("without").(*py.Object)
	if without == nil {
		without = py.NewObject()
	}
	for _, rel := range names {
		key, copied := bytesToText(rel), filepath.Join(where, "files", rel)
		without.Delete(key)
		info, err := os.Lstat(s.at(rel))
		if errors.Is(err, fs.ErrNotExist) {
			rows.Delete(key)
			os.Remove(copied)
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		kept := info.Size() <= copyFile && copy2(s.at(rel), copied) == nil
		if !kept { // then it is never brought back
			os.Remove(copied)
			without.Set(key, stamp(info))
		}
		rows.Set(key, kept)
	}
	saved.Set("without", without)
	return writeWhole(list, []byte(toJSON(saved)))
}
