package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/KakkoiDev/untildone/internal/guard"
)

// gitHub finds projects, not pages: for "what do people use for this today" that is often the better answer. Its API is made for
// programs and needs no key for about ten searches a minute.
type gitHub struct {
	*web
	name     string
	site     string // the host of the addresses that are projects
	api, raw *url.URL
}

const (
	gitHubQuery = 256       // characters; GitHub refuses a longer one
	readmeBytes = 256 << 10 // much more than any model here reads
)

func newGitHub(w *web, base *url.URL) *gitHub {
	if base != nil {
		return &gitHub{web: w, name: "GitHub at " + shown(base), site: base.Host, api: base, raw: base.JoinPath("raw")}
	}
	return &gitHub{web: w, name: "GitHub", site: "github.com",
		api: &url.URL{Scheme: "https", Host: "api.github.com", Path: "/"}, raw: &url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/"}}
}

func (g *gitHub) Name() string { return g.name }

func (g *gitHub) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	query = cut(query, gitHubQuery)
	ctx, cancel := g.within(ctx)
	defer cancel()
	found, err := g.projects(ctx, query, max)
	if err != nil || len(found) > 0 || len(strings.Fields(query)) <= 5 {
		return found, err
	}
	// GitHub wants every word of the query in the name or the description of a project. No project has a whole sentence there, so a
	// question finds nothing, and its three or four words that matter find a lot.
	if words := keywords(query); words != "" {
		return g.projects(ctx, words, max)
	}
	return found, nil
}

func (g *gitHub) projects(ctx context.Context, query string, max int) ([]Result, error) {
	u := *g.api.JoinPath("search/repositories")
	u.RawQuery = url.Values{"q": {query}, "sort": {"stars"}, "per_page": {strconv.Itoa(max)}}.Encode()
	got, err := g.ask(ctx, &u, "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	var said struct{ Items *[]project }
	if err := json.Unmarshal(got.body, &said); err != nil || said.Items == nil {
		return nil, fmt.Errorf("%s answered with something that untildone does not understand", g.name)
	}
	var found []Result
	for _, p := range *said.Items {
		found = append(found, Result{p.FullName, p.HTMLURL, p.snippet()})
	}
	return tidy(found, max), nil
}

// ask is one request to the API or for a raw file; anything but 200 is an error.
func (g *gitHub) ask(ctx context.Context, u *url.URL, accept string) (*answer, error) {
	got, err := g.get(ctx, u, home(u), g.name, accept, nil)
	if err != nil {
		return nil, err
	}
	switch said := strings.ToLower(string(got.body[:min(len(got.body), 4096)])); {
	case got.status == http.StatusOK:
		return got, nil
	case got.status == http.StatusTooManyRequests, got.status == http.StatusForbidden &&
		(got.header.Get("X-Ratelimit-Remaining") == "0" || got.header.Get("Retry-After") != "" || strings.Contains(said, "rate limit")):
		return nil, &plain{fmt.Sprintf("%s takes no more questions for now: without a key it allows only a few a minute. It works again %s", g.name, again(got.header, time.Now())), ErrLimit}
	case refused(got.status):
		return nil, &plain{fmt.Sprintf("%s does not answer us (HTTP %d)", g.name, got.status), ErrBlocked}
	}
	return nil, fmt.Errorf("%s answered with HTTP %d %s", g.name, got.status, http.StatusText(got.status))
}

// again is when GitHub answers again, by its own headers.
func again(header http.Header, now time.Time) string {
	var at time.Time
	if wait, err := strconv.Atoi(header.Get("Retry-After")); err == nil {
		at = now.Add(time.Duration(min(wait, 1e6)) * time.Second)
	} else if reset, err := strconv.ParseInt(header.Get("X-Ratelimit-Reset"), 10, 64); err == nil {
		at = time.Unix(reset, 0)
	}
	wait := at.Sub(now).Round(time.Second)
	if wait <= 0 || wait > 24*time.Hour {
		return "in about a minute" // it did not say, or one of the two clocks is wrong
	}
	return fmt.Sprintf("at %s (in %v)", at.Local().Format("15:04:05"), wait)
}

type project struct {
	FullName    string `json:"full_name"`
	HTMLURL     string `json:"html_url"`
	Description string
	Stars       int    `json:"stargazers_count"`
	Pushed      string `json:"pushed_at"`
	Language    string
	Archived    bool
	License     *struct {
		SPDX string `json:"spdx_id"`
	}
}

// snippet is the description and what tells a living project from a dead one. A model remembers names; this it cannot know.
func (p project) snippet() string {
	facts := []string{thousands(p.Stars) + " stars"}
	if p.Stars == 1 {
		facts[0] = "1 star"
	}
	if day, err := time.Parse(time.RFC3339, p.Pushed); err == nil {
		facts = append(facts, "last change "+day.Format(time.DateOnly))
	}
	if p.Language != "" {
		facts = append(facts, p.Language)
	}
	switch {
	case p.License == nil:
		facts = append(facts, "no licence stated")
	case p.License.SPDX == "" || p.License.SPDX == "NOASSERTION":
		facts = append(facts, "a licence of its own")
	default:
		facts = append(facts, "licence "+p.License.SPDX)
	}
	if p.Archived {
		facts = append(facts, "archived: no longer maintained")
	}
	about := cut(oneLine(p.Description), snipChars-200) // some are pages long, and the facts must not be what is cut off
	if about != "" {
		if !strings.ContainsAny(about[len(about)-1:], ".!?") {
			about += "."
		}
		about += " "
	}
	return about + strings.Join(facts, ", ")
}

func thousands(n int) string {
	text := strconv.Itoa(n)
	for at := len(text) - 3; at > 0; at -= 3 {
		text = text[:at] + "," + text[at:]
	}
	return text
}

var filler = set(`the and for with from into onto that this these those there their them they are was were been being have has had does did can could
	should would will shall may might must not but you your our who whom whose what which when where why how all any some each every more most many much
	very just only also than then too about over under between out off its it's i'd i'm let's get got give make makes making made create build write
	want wants need needs find finding look looking search use uses used using help please like way ways good better best great latest newest
	new recent current today now simple easy something anything someone`)

// keywords are the first four words of a sentence that can be in the name or the description of a project.
func keywords(query string) string {
	var out []string
	for _, word := range strings.Fields(query) {
		word = strings.ToLower(strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
		if len([]rune(word)) >= 3 && strings.IndexFunc(word, unicode.IsLetter) >= 0 && !filler[word] && !strings.Contains(" "+strings.Join(out, " ")+" ", " "+word+" ") {
			if out = append(out, word); len(out) == 4 {
				break
			}
		}
	}
	return strings.Join(out, " ")
}

// Read gives the README of a project, and any other address as the page it is.
func (g *gitHub) Read(ctx context.Context, address string, maxChars int) (string, error) {
	ctx, cancel := g.within(ctx)
	defer cancel()
	if owner, repo := g.project(address); repo != "" {
		text, err := g.readme(ctx, owner, repo)
		if ctx.Err() != nil {
			return "", err
		}
		if text != "" {
			if maxChars <= 0 {
				maxChars = pageChars
			}
			return cut(text, maxChars), nil
		}
		// no README, or something that only looks like a project (github.com/topics/ocr): the page may still say something
	}
	return g.web.Read(ctx, address, maxChars)
}

var part = regexp.MustCompile(`^[\w.-]+$`)

func (g *gitHub) project(address string) (owner, repo string) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || !isHTTP(u) || !strings.EqualFold(strings.TrimPrefix(strings.ToLower(u.Host), "www."), g.site) {
		return "", ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || !part.MatchString(parts[0]) || !part.MatchString(parts[1]) || strings.Trim(parts[0], ".") == "" || strings.Trim(parts[1], ".") == "" {
		return "", ""
	}
	return parts[0], strings.TrimSuffix(parts[1], ".git")
}

func (g *gitHub) readme(ctx context.Context, owner, repo string) (string, error) {
	var first error
	for _, try := range []struct {
		at     *url.URL
		accept string
	}{
		{g.raw.JoinPath(owner, repo, "HEAD/README.md"), ""},                            // counts for no limit
		{g.api.JoinPath("repos", owner, repo, "readme"), "application/vnd.github.raw"}, // knows README.rst, docs/README.md and the like
	} {
		got, err := g.ask(ctx, try.at, try.accept)
		if err == nil {
			var text string
			if text, err = decode(got.body, got.kind, g.name); err == nil {
				if text = markdown(text); text != "" {
					return text, nil
				}
			}
		}
		if first == nil {
			first = err
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			break
		}
	}
	return "", first
}

const code = "`[^`\n]+`" // comes first below, so that what is in it stays

var (
	pictureEnd = regexp.MustCompile(`^(?:\([^()]*\)|\[[^\]]*\])`)
	tags       = regexp.MustCompile(`(?i)` + code +
		`|</?(?:a|abbr|b|big|blockquote|br|center|code|dd|del|details|div|dl|dt|em|figcaption|figure|font|h[1-6]|hr|i|iframe|img|ins|kbd|li|ol|p|picture|pre|q|s|small` +
		`|source|span|strike|strong|sub|summary|sup|svg|table|tbody|td|tfoot|th|thead|tr|tt|u|ul|video)(?:[\s/][^<>]*)?>` +
		`|&(?:[a-z][a-z0-9]*|#[0-9]+|#x[0-9a-f]+);`)
	// "[//]: # (words)" is a link that nothing uses: a comment, too
	linkComment = regexp.MustCompile(`(?mi)^ {0,3}\[(?://|comment)[^\]\n]*\]:[^\n]*$`)
	emptyLink   = regexp.MustCompile(code + `|\[\s*\](?:\([^()]*\)|\[[^\]]*\])`)
	fence       = regexp.MustCompile("^ {0,3}(```+|~~~+)")
	remark      = regexp.MustCompile(`^ {0,3}<!--`) // at the start of a line: it ends at its mark and nowhere else, whatever is in it
)

// markdown leaves a README as it is, which models read well, without what is only for the eye: pictures, badges and HTML. Blocks of
// code are not touched.
func markdown(text string) string {
	if len(text) > readmeBytes {
		text = strings.ToValidUTF8(text[:readmeBytes], "")
	}
	var out, prose strings.Builder
	flush := func() {
		s := between(prose.String(), "<!--", "-->", nil)
		s = without(linkComment, s)
		s = between(s, "![", "]", pictureEnd)
		s = without(tags, s)
		out.WriteString(without(emptyLink, s))
		prose.Reset()
	}
	end := ""       // of the block of code we are in
	unseen := false // are we in a comment that began with its line?
	for line := range strings.Lines(strings.ReplaceAll(text, "\r\n", "\n")) {
		if unseen || end == "" && remark.MatchString(line) {
			for more := true; more; { // what is behind the comment can begin the next one
				if unseen {
					_, line, more = strings.Cut(line, "-->")
					unseen = !more
				} else {
					var before string
					before, line, more = strings.Cut(line, "<!--")
					prose.WriteString(before)
					unseen = more
				}
			}
			continue
		}
		mark := fence.FindStringSubmatch(line)
		switch {
		case end == "" && mark == nil:
			prose.WriteString(line)
			continue
		case end == "":
			flush()
			end = mark[1]
		case mark != nil && strings.HasPrefix(mark[1], end) && strings.TrimSpace(line) == mark[1]:
			end = ""
		}
		out.WriteString(line)
	}
	flush()

	var b strings.Builder
	empty := false
	for line := range strings.Lines(strings.Map(guard.Visible, out.String())) {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		if strings.Trim(line, " \t\\|·•") == "" { // also what is left between two badges
			empty = b.Len() > 0
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		if empty {
			b.WriteByte('\n')
		}
		empty = false
		b.WriteString(line)
	}
	return strings.TrimSpace(b.String())
}

// between takes out what begins with open and ends with shut and, if given, with what follows that; what is in `code` stays. Where the
// next shut is, is looked for once for all that begin before it: a regular expression reads the rest of the text again for each.
func between(text, open, shut string, follows *regexp.Regexp) string {
	var b strings.Builder
	kept, mark, end := 0, -1, -1 // mark is the next shut, end where the part ends then, -1 for no such part
	for i := 0; i < len(text); {
		at := strings.IndexAny(text[i:], "`"+open[:1])
		if at < 0 {
			break
		}
		i += at
		if text[i] == '`' {
			if n := strings.IndexAny(text[i+1:], "`\n"); n > 0 && text[i+1+n] == '`' {
				i += n + 1
			}
			i++
			continue
		}
		if !strings.HasPrefix(text[i:], open) {
			i++
			continue
		}
		if from := i + len(open); mark < from {
			mark, end = len(text), -1
			if n := strings.Index(text[from:], shut); n >= 0 {
				mark = from + n
				end = mark + len(shut)
				if follows != nil {
					if found := follows.FindStringIndex(text[end:]); found != nil {
						end += found[1]
					} else {
						end = -1
					}
				}
			}
		}
		if end < 0 {
			i++
			continue
		}
		b.WriteString(text[kept:i])
		i, kept = end, end
	}
	return b.String() + text[kept:]
}

func without(what *regexp.Regexp, text string) string {
	return what.ReplaceAllStringFunc(text, func(found string) string {
		switch found[0] {
		case '`':
			return found
		case '&':
			return html.UnescapeString(found)
		}
		return ""
	})
}
