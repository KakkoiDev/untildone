package llm

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Kept are replies that outlive the process that asked for them (replies.json).
//
// A worker or a server that dies in the middle of a reply used to take all of it along. Writing a file takes a small model
// longer than some machines stay up: with a kill every 20 seconds a 1.7B never finished one, and the step ended with
// nothing. So the text is saved while it arrives, and the same question later goes on where it stopped.
type Kept struct {
	Secret func(text string) bool // such a reply is not kept, because it has the key in it; may be nil

	path    string
	savedAt time.Time
	grown   int
	now     *py.Object      // key: {"half", "stuck"} or {"whole", "finish", "used"}
	before  map[string]bool // whole ones of an earlier worker
}

var clock = time.Now

// NewKept reads what an earlier worker left.
func NewKept(path string) *Kept {
	k := &Kept{path: path, now: py.NewObject(), before: map[string]bool{}}
	found, _ := task.ReadJSON(path).(*py.Object)
	replies, good := found.Get("replies").(*py.Object)
	if !good {
		return k
	}
	k.grown = whole(found.Get("grown"))
	for _, key := range replies.Keys() {
		if row, good := replies.Get(key).(*py.Object); good {
			k.now.Set(key, row)
			k.before[key] = row.Has("whole")
		}
	}
	return k
}

// Key of a question: the same in every process, and in the Python program.
func Key(messages []Message) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(py.Dumps(messages, true))))[:16]
}

func (k *Kept) row(key string) *py.Object {
	row, _ := k.now.Get(key).(*py.Object)
	return row
}

// save: a file that cannot be written only means that nothing is kept.
func (k *Kept) save() {
	k.savedAt = clock()
	for k.now.Len() > 8 {
		k.now.Delete(k.now.Keys()[0])
	}
	_ = task.WriteJSON(k.path, py.NewObject("grown", k.grown, "replies", k.now))
}

// count adds one to a number of the row; false when that makes more than three, and then the row is dropped.
func (k *Kept) count(key, name string) bool {
	row := k.row(key)
	row.Set(name, whole(row.Get(name))+1)
	good := row.Get(name).(int) <= 3
	if !good {
		k.now.Delete(key)
	}
	k.save()
	return good
}

// Whole is a complete reply that an earlier worker got but could not use before it died. Not more than three times: it may
// be what kills it.
func (k *Kept) Whole(key string) (Reply, bool) {
	row := k.row(key)
	if !k.before[key] || !row.Has("whole") {
		return Reply{}, false
	}
	delete(k.before, key)
	return Reply{Text: row.String("whole"), Finish: row.String("finish")}, k.count(key, "used")
}

// Half is the beginning of the reply to the same question, or "". Dropped when three tries in a row could not add anything.
func (k *Kept) Half(key string) string {
	if row := k.row(key); row.Has("half") && k.count(key, "stuck") {
		return row.String("half")
	}
	return ""
}

// Untried takes back the try that Half counted: the server was away, so the half reply was not what stopped it.
func (k *Kept) Untried(key string) {
	if row := k.row(key); row.Has("half") {
		row.Set("stuck", max(0, whole(row.Get("stuck"))-1))
		k.save()
	}
}

// Drop: a half reply that the server cannot go on from is not tried again.
func (k *Kept) Drop(key string) {
	if k.row(key).Has("half") {
		k.now.Delete(key)
		k.save()
	}
}

// secret drops the reply to this question when it has the key in it: then the question is asked again.
func (k *Kept) secret(key, text string) bool {
	if k.Secret == nil || !k.Secret(text) {
		return false
	}
	k.now.Delete(key)
	k.save()
	return true
}

// Grow saves the text that has arrived, not more than once a second unless now.
func (k *Kept) Grow(key, text string, now bool) {
	if !now && clock().Sub(k.savedAt) <= time.Second {
		return
	}
	if k.secret(key, text) {
		return
	}
	more := py.Len(text) - py.Len(k.row(key).String("half"))
	if py.Strip(text) == "" || more <= 0 {
		return
	}
	k.now.Set(key, py.NewObject("half", text, "stuck", 0))
	k.grown += more // the supervisor sees this as progress
	k.save()
}

// Longer says whether there is more of the reply now than half.
func (k *Kept) Longer(key, half string) bool {
	return py.Len(k.row(key).String("half")) > py.Len(half)
}

// Complete: the reply has come to its end, or was cut and will be asked for again.
func (k *Kept) Complete(key string, reply Reply) {
	if k.secret(key, reply.Text) {
		return
	}
	k.now.Delete(key)
	if reply.Cut == "" && py.Strip(reply.Text) != "" {
		k.now.Set(key, py.NewObject("whole", reply.Text, "finish", reply.Finish, "used", 0))
	}
	k.save()
}

// TurnOver: the turn is in the state now, so its replies must not be used again. A half one may still be.
func (k *Kept) TurnOver() {
	left := py.NewObject()
	for _, key := range k.now.Keys() {
		if k.row(key).Has("half") {
			left.Set(key, k.row(key))
		}
	}
	if left.Len() < k.now.Len() {
		k.now = left
		k.save()
	}
	k.before = map[string]bool{}
}
