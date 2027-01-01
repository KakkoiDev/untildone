package search

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
)

var (
	errPrivate = errors.New("an address of this computer or its network")
	errScheme  = errors.New("only http and https are read")
	errRounds  = fmt.Errorf("it sends us on more than %d times", maxRedirect)
	errSlow    = errors.New("too slow") // our own limit, not the caller's
)

// web is the part that all providers share: the limits, and reading a page.
type web struct {
	limit   time.Duration
	private bool
	version string
	proxy   func(*http.Request) (*url.URL, error) // nil, nil: go there directly
	lookup  func(ctx context.Context, host string) ([]netip.Addr, error)
}

func newWeb() *web {
	return &web{limit: patience, proxy: http.ProxyFromEnvironment, lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}}
}

type answer struct {
	status int
	kind   string // the Content-Type
	header http.Header
	body   []byte
	url    *url.URL // after the redirects
}

func isHTTP(u *url.URL) bool { return u.Scheme == "http" || u.Scheme == "https" }

func (w *web) within(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeoutCause(ctx, w.limit, errSlow)
}

func (w *web) agent() string {
	version := w.version
	if version == "" {
		version = "dev"
	}
	return "untildone/" + version + " (+https://github.com/KakkoiDev/untildone)"
}

// client is made for each request and keeps nothing: no cookies, no connections. home ("host:port") is the search engine the
// user chose, which may be on this computer.
func (w *web) client(home string) *http.Client {
	return &http.Client{
		Transport: &route{w, home},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirect {
				return errRounds
			}
			if !isHTTP(req.URL) {
				return errScheme
			}
			req.URL.User = nil
			req.Header.Del("Referer") // Go adds it, and it would tell the next site what was searched for
			return nil
		},
	}
}

// route takes each request, those after a redirect too, directly or through the proxy of the environment (HTTPS_PROXY, HTTP_PROXY,
// NO_PROXY). The model server is asked without one (internal/llm), but the way out to the internet can be a proxy only.
type route struct {
	web  *web
	home string
}

func (r *route) RoundTrip(req *http.Request) (*http.Response, error) {
	proxy, err := r.web.proxy(req)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 256 << 10}
	if proxy == nil {
		transport.DialContext = r.dial
		return transport.RoundTrip(req)
	}
	// All connections of this transport go to the proxy, wherever that is. The address of the page has to be looked at before.
	if !r.web.private && !strings.EqualFold(home(req.URL), r.home) && r.web.inside(req.Context(), req.URL) {
		return nil, errPrivate
	}
	transport.Proxy = http.ProxyURL(proxy)
	res, err := transport.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("through the proxy %s: %w", proxy.Host, err)
	}
	return res, nil
}

func (r *route) dial(ctx context.Context, network, address string) (net.Conn, error) {
	var dialer net.Dialer
	if !r.web.private && !strings.EqualFold(address, r.home) {
		// Here the name is already an address. Asked any earlier, a name could mean one thing now and another when it counts.
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			if at, err := netip.ParseAddrPort(address); err != nil || !public(at.Addr()) {
				return errPrivate
			}
			return nil
		}
	}
	return dialer.DialContext(ctx, network, address)
}

// inside: does the address lead to this computer or its network, as far as can be known before the proxy opens it? A name that
// cannot be looked up is let through: behind many proxies only the proxy can.
func (w *web) inside(ctx context.Context, u *url.URL) bool {
	host, err := sentHost(u)
	if err != nil {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return !public(ip)
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	last := host[strings.LastIndexByte(host, '.')+1:]
	if last == "localhost" || last == "" || last[0] >= '0' && last[0] <= '9' {
		return true // no name ends with a number: 127.1, 2130706433 and 0x7f.1 are other ways to write 127.0.0.1
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTime)
	defer cancel()
	found, err := w.lookup(ctx, host)
	return err == nil && len(found) > 0 && !slices.ContainsFunc(found, public)
}

// sentHost is the host as Go writes it into a request. Names with letters such as 日本 are sent in another
// form (xn--...), and what is checked has to be what is sent.
func sentHost(u *url.URL) (string, error) {
	var sent bytes.Buffer
	if err := (&http.Request{Method: "GET", URL: &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/"}}).Write(&sent); err != nil {
		return "", err
	}
	req, err := http.ReadRequest(bufio.NewReader(&sent))
	if err != nil {
		return "", err
	}
	return (&url.URL{Host: req.Host}).Hostname(), nil
}

// get asks once. who is the name of the other side in errors, kind what we would like to get
// ("" for no matter), and accept can refuse an answer before its body is read.
func (w *web) get(ctx context.Context, u *url.URL, home, who, kind string, accept func(*http.Response) error) (*answer, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", w.agent())
	if kind != "" {
		req.Header.Set("Accept", kind)
	}
	res, err := w.client(home).Do(req)
	if err != nil {
		return nil, w.explain(ctx, err, who)
	}
	defer res.Body.Close()
	if accept != nil {
		if err := accept(res); err != nil {
			return nil, err
		}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, largest))
	if err != nil {
		return nil, w.explain(ctx, err, who)
	}
	return &answer{res.StatusCode, res.Header.Get("Content-Type"), res.Header, body, res.Request.URL}, nil
}

// explain says in plain words why there is no answer.
func (w *web) explain(ctx context.Context, err error, who string) error {
	var outer *url.Error
	if errors.As(err, &outer) {
		err = outer.Err // without the address, which has the whole query in it
	}
	var name *net.DNSError
	switch {
	case ctx.Err() != nil && context.Cause(ctx) == errSlow:
		return &plain{fmt.Sprintf("%s did not answer within %v. Try again later", who, w.limit), context.DeadlineExceeded}
	case ctx.Err() != nil:
		return &plain{who + " was not asked to the end: stopped", ctx.Err()}
	case errors.Is(err, errPrivate):
		return &plain{who + " leads to an address of this computer or its network. Only pages on the internet are read", errPrivate}
	case errors.Is(err, errScheme), errors.Is(err, errRounds):
		return &plain{fmt.Sprintf("could not read %s: %v", who, err), err}
	case errors.As(err, &name) && name.IsNotFound:
		return &plain{fmt.Sprintf("could not reach %s: the name %s is not known. Is this computer connected to the internet?", who, name.Name), err}
	}
	return &plain{fmt.Sprintf("could not reach %s: %v. Is this computer connected to the internet?", who, err), err}
}

// refused: 403 and 429 say it openly; 202 comes with a puzzle for people in place of the page.
func refused(status int) bool {
	return status == http.StatusAccepted || status == http.StatusForbidden || status == http.StatusTooManyRequests
}

func (w *web) Read(ctx context.Context, address string, maxChars int) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || !isHTTP(u) || u.Hostname() == "" {
		return "", fmt.Errorf("%q cannot be read: only full addresses that begin with http:// or https:// can", cut(oneLine(address), titleChars))
	}
	u.User = nil
	if maxChars <= 0 {
		maxChars = pageChars
	}
	who := shown(u)
	ctx, cancel := w.within(ctx)
	defer cancel()
	got, err := w.get(ctx, u, "", who, "", func(res *http.Response) error {
		if refused(res.StatusCode) {
			return &plain{fmt.Sprintf("%s does not let programs read it (HTTP %d). Use another page", who, res.StatusCode), ErrBlocked}
		}
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("%s has no page to read: HTTP %d %s", who, res.StatusCode, http.StatusText(res.StatusCode))
		}
		if kind := res.Header.Get("Content-Type"); mediaType(kind) != "application/octet-stream" { // which means "I do not know"
			return textual(kind, who)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	// Some servers call everything text, and some say nothing: look at the first bytes, too.
	sniffed := http.DetectContentType(got.body)
	if err := textual(sniffed, who); err != nil && !(strings.HasPrefix(mediaType(got.kind), "text/") && letters(sniffed, got.body)) {
		return "", err
	}
	page, err := decode(got.body, got.kind, who)
	if err != nil {
		return "", err
	}
	kind := mediaType(got.kind)
	if kind == "text/html" || kind == "application/xhtml+xml" || (kind == "" || kind == "application/octet-stream") && mediaType(sniffed) == "text/html" {
		page = pageText(page)
	} else {
		page = squeeze(page)
	}
	if page == "" {
		return "", fmt.Errorf("%s has no text without its scripts, and scripts are not run. Use another page", who)
	}
	return cut(page, maxChars), nil
}

// letters: a picture or a sound is known by its first bytes, and some of these are words: BM, ID3, GIF89a. What goes on as text is
// one. A PDF can be all letters and is none.
func letters(sniffed string, body []byte) bool {
	return sniffed != "application/pdf" && sniffed != "application/postscript" &&
		!slices.ContainsFunc(body[:min(len(body), 512)], func(b byte) bool { return b < ' ' && !strings.ContainsRune("\t\n\f\r\x1b", rune(b)) })
}

func mediaType(header string) string {
	kind, _, _ := mime.ParseMediaType(header) // the kind is good even when a parameter is not
	if kind == "" {
		kind, _, _ = strings.Cut(header, ";")
	}
	return strings.ToLower(strings.TrimSpace(kind))
}

func textual(header, who string) error {
	kind := mediaType(header)
	switch {
	case kind == "", strings.HasPrefix(kind, "text/"), kind == "application/json", kind == "application/xml",
		strings.HasSuffix(kind, "+xml") && !strings.HasPrefix(kind, "image/"), strings.HasSuffix(kind, "+json"):
		return nil
	case kind == "application/octet-stream":
		return fmt.Errorf("%s is no text but a file of data. Only web pages and text are read", who)
	}
	return fmt.Errorf("%s is no text but %s. Only web pages and text are read", who, kind)
}

// public: can anyone on the internet reach it? All that is reserved for something else counts as inside.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is6() {
		if nat64.Contains(ip) { // how a network with IPv6 only reaches the old addresses: the last four bytes are the real one
			b := ip.As16()
			return public(netip.AddrFrom4([4]byte(b[12:])))
		}
		if !global6.Contains(ip) {
			return false
		}
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, block := range reserved {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}

var (
	nat64    = netip.MustParsePrefix("64:ff9b::/96")
	global6  = netip.MustParsePrefix("2000::/3")
	reserved = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"), // the network of a provider, and of Tailscale
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("2001::/32"), // these two carry an old address inside
		netip.MustParsePrefix("2002::/16"),
	}
)

func isUTF16(body []byte) bool {
	return bytes.HasPrefix(body, []byte("\xfe\xff")) || bytes.HasPrefix(body, []byte("\xff\xfe"))
}
