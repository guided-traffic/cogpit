package cluster

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/guided-traffic/cogpit/internal/testkit"
)

// raceFixture is a raceDialer over a fixed lookup and a dial that answers per address: a listener's
// address connects, a dropped one waits until its context ends (a node gone, its packets dropped),
// a refused one fails at once.
type raceFixture struct {
	mu        sync.Mutex
	dialled   []string
	cancelled map[string]chan struct{} // closed when a dropped dial's context ended
	dropped   map[string]bool
	refused   map[string]bool
	target    string // where an address that neither drops nor refuses connects to
}

func newRaceFixture(t *testing.T) *raceFixture {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return &raceFixture{cancelled: map[string]chan struct{}{}, dropped: map[string]bool{}, refused: map[string]bool{}, target: ln.Addr().String()}
}

func (f *raceFixture) dialer(stagger time.Duration, ips ...string) *raceDialer {
	return &raceDialer{
		lookup: func(context.Context, string) ([]net.IPAddr, error) {
			out := make([]net.IPAddr, 0, len(ips))
			for _, ip := range ips {
				out = append(out, net.IPAddr{IP: net.ParseIP(ip)})
			}
			return out, nil
		},
		dial:    f.dial,
		stagger: stagger,
		timeout: time.Minute,
	}
}

func (f *raceFixture) drop(addr string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped[addr] = true
	f.cancelled[addr] = make(chan struct{})
	return f.cancelled[addr]
}

func (f *raceFixture) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	f.mu.Lock()
	f.dialled = append(f.dialled, addr)
	dropped, refused, done := f.dropped[addr], f.refused[addr], f.cancelled[addr]
	f.mu.Unlock()
	switch {
	case dropped:
		<-ctx.Done()
		close(done)
		return nil, &net.OpError{Op: "dial", Net: network, Err: ctx.Err()}
	case refused:
		return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
	}
	return (&net.Dialer{}).DialContext(ctx, network, f.target)
}

func (f *raceFixture) dials() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dialled...)
}

// An address that drops the dial does not hold the connection: the next one is dialled after the
// stagger, connects, and the dropped dial is ended.
func TestRaceDialerPassesAnAddressThatDropsTheDial(t *testing.T) {
	f := newRaceFixture(t)
	ended := f.drop("10.18.15.11:6443")
	conn, err := f.dialer(time.Millisecond, "10.18.15.11", "10.18.15.12", "10.18.15.13").DialContext(context.Background(), "tcp", "api.cogpit.test:6443")
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	<-ended // the race's win ended the dropped dial
	got := map[string]bool{}
	for _, a := range f.dials() {
		got[a] = true
	}
	if !got["10.18.15.11:6443"] || !got["10.18.15.12:6443"] {
		t.Errorf("dialled %v, want 10.18.15.11:6443 and 10.18.15.12:6443", f.dials())
	}
}

// A refused dial starts the next address at once: no stagger to wait out.
func TestRaceDialerMovesOnAtOnceAfterARefusal(t *testing.T) {
	f := newRaceFixture(t)
	f.refused["10.18.15.11:6443"] = true
	conn, err := f.dialer(time.Hour, "10.18.15.11", "10.18.15.12").DialContext(context.Background(), "tcp", "api.cogpit.test:6443")
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if got := f.dials(); len(got) != 2 {
		t.Errorf("dialled %v, want both addresses", got)
	}
}

// When every address fails, the error is the first address's, as Go's own dialer returns it.
func TestRaceDialerReturnsTheFirstAddresssError(t *testing.T) {
	f := newRaceFixture(t)
	f.refused["10.18.15.11:6443"] = true
	f.refused["10.18.15.12:6443"] = true
	_, err := f.dialer(time.Hour, "10.18.15.11", "10.18.15.12").DialContext(context.Background(), "tcp", "api.cogpit.test:6443")
	var opErr *net.OpError
	if !errors.As(err, &opErr) || !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("err %v (%T), want the refusal as a *net.OpError", err, err)
	}
}

// A lookup that fails ends as Go's dialer ends it: a *net.OpError around the *net.DNSError, which
// the connect's stages and error classes read (connectstages.go, connecttrace.go).
func TestRaceDialerKeepsALookupsError(t *testing.T) {
	r := &raceDialer{
		lookup: func(context.Context, string) ([]net.IPAddr, error) {
			return nil, &net.DNSError{Err: "no such host", Name: "api.cogpit.test", IsNotFound: true}
		},
		dial: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("dialled after a failed lookup")
			return nil, nil
		},
		stagger: time.Hour,
	}
	_, err := r.DialContext(context.Background(), "tcp", "api.cogpit.test:6443")
	var dnsErr *net.DNSError
	var opErr *net.OpError
	if !errors.As(err, &opErr) || !errors.As(err, &dnsErr) || err.Error() != "dial tcp: lookup api.cogpit.test: no such host" {
		t.Fatalf("err %q (%T)", err, err)
	}
}

// An address needs no lookup, and a network of one family dials only that family's addresses.
func TestRaceDialerAddressesAndFamilies(t *testing.T) {
	f := newRaceFixture(t)
	r := f.dialer(time.Hour, "fd00::1", "10.18.15.12")
	r.lookup = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		if host == "127.0.0.1" {
			t.Error("looked up an address")
		}
		return []net.IPAddr{{IP: net.ParseIP("fd00::1")}, {IP: net.ParseIP("10.18.15.12")}}, nil
	}
	for _, c := range []struct{ network, address, want string }{
		{"tcp", "127.0.0.1:6443", "127.0.0.1:6443"},
		{"tcp4", "api.cogpit.test:6443", "10.18.15.12:6443"},
	} {
		f.mu.Lock()
		f.dialled = nil
		f.mu.Unlock()
		conn, err := r.DialContext(context.Background(), c.network, c.address)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
		if got := f.dials(); len(got) != 1 || got[0] != c.want {
			t.Errorf("%s %s dialled %v, want [%s]", c.network, c.address, got, c.want)
		}
	}
}

// The tcp stage of a connect that worked names the addresses that did not answer beside the one
// reached, and its time runs from the first dial: a node gone is seen, not hidden in the API's time.
func TestTCPStageNamesTheAddressesThatDidNotAnswer(t *testing.T) {
	t0 := time.Now()
	s := &connectStages{limit: 15 * time.Second, dials: []stageDial{
		{addr: "10.18.15.11:6443", start: t0, end: t0.Add(362 * time.Millisecond), err: context.Canceled},
		{addr: "10.18.15.13:6443", start: t0.Add(250 * time.Millisecond), end: t0.Add(251 * time.Millisecond), err: syscall.ECONNREFUSED},
		{addr: "10.18.15.12:6443", start: t0.Add(251 * time.Millisecond), end: t0.Add(362 * time.Millisecond)},
		{addr: "10.18.15.14:6443", start: t0.Add(300 * time.Millisecond)}, // ended after the stages were taken
	}}
	st := s.tcpStage(nil)
	want := "10.18.15.12:6443 reached; 10.18.15.11:6443 had not answered; " +
		"10.18.15.13:6443 refused the connection: nothing listens there, or a firewall refuses it; " +
		"10.18.15.14:6443 had not answered"
	if st.Result != StageOK || st.Text != want || st.Took != 362*time.Millisecond {
		t.Errorf("tcp stage %s %q (%s),\nwant ok %q (362ms)", st.Result, st.Text, st.Took, want)
	}
	one := &connectStages{dials: []stageDial{{addr: "127.0.0.1:6443", start: t0, end: t0.Add(time.Millisecond)}}}
	if st := one.tcpStage(nil); st.Text != "127.0.0.1:6443 reached" {
		t.Errorf("one address: %q", st.Text)
	}
}

// A connect through the race dialer still reports what its request did: the lookup the dialer made
// and the address it reached, from the request's own httptrace hooks (D-114).
func TestConnectStagesThroughTheRaceDialer(t *testing.T) {
	ca := testkit.NewTestCA(t, "cogpit stages CA")
	srv := testkit.NewFakeAPIServerWithCert(testkit.FakeAPIOptions{Token: secretToken}, ca.Issue(t, "api.cogpit.test"))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "https://"))
	dns := &fakeDNS{names: map[string]net.IP{"api.cogpit.test.": net.IPv4(127, 0, 0, 1)}}
	resolver := &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go dns.serve(server)
		return client, nil
	}}
	r := newRaceDialer()
	r.lookup = resolver.LookupIPAddr
	path := writeTLSKubeconfig(t, tlsCluster{server: "https://api.cogpit.test:" + port, caData: ca.PEM()})
	got, err := stagesConnect(t, path, r.DialContext)
	if err != nil {
		t.Fatal(err)
	}
	wantStages(t, got,
		[3]string{StageKubeconfig, StageOK, "server https://api.cogpit.test:" + port},
		[3]string{StageDNS, StageOK, "api.cogpit.test: 127.0.0.1"},
		[3]string{StageTCP, StageOK, "127.0.0.1:" + port + " reached"},
		[3]string{StageTLS, StageOK, "with api.cogpit.test"},
		[3]string{StageAPI, StageOK, "Kubernetes v"})
}
