package cluster

import (
	"context"
	"net"
	"time"
)

// Dialling an API server whose name gives several addresses (D-184). Go's own dialer tries them one
// after the other and splits its timeout between them, so an address that drops packets (a control
// plane node gone, its DNS record left) costs every new connection a third of 30 s before the next
// is tried. raceDialer starts the next address dialStagger after the last one, or at once when the
// last one failed, and keeps the first connection made (RFC 8305's Connection Attempt Delay,
// without its address family sorting). The lookup and every dial run with the request's context,
// so httptrace's DNS and connect hooks see each of them (connectstages.go, D-114).

const (
	dialStagger   = 250 * time.Millisecond
	dialTimeout   = 30 * time.Second // client-go's own dialer's, for the whole race
	dialKeepAlive = 30 * time.Second
	opDial        = "dial" // net.OpError.Op of a dial
)

type raceDialer struct {
	lookup  func(ctx context.Context, host string) ([]net.IPAddr, error)
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
	stagger time.Duration
	timeout time.Duration
}

func newRaceDialer() *raceDialer {
	return &raceDialer{
		lookup:  net.DefaultResolver.LookupIPAddr,
		dial:    (&net.Dialer{KeepAlive: dialKeepAlive}).DialContext,
		stagger: dialStagger,
		timeout: dialTimeout,
	}
}

type dialResult struct {
	i    int
	conn net.Conn
	err  error
}

// DialContext dials address, a host and port, racing the host's addresses. It returns the first
// connection made, else the first address's error; a failed lookup ends as Go's dialer ends it.
func (r *raceDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if r.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || net.ParseIP(host) != nil {
		return r.dial(ctx, network, address)
	}
	ips, err := r.lookup(ctx, host)
	if err != nil {
		return nil, &net.OpError{Op: opDial, Net: network, Err: err}
	}
	var addrs []string
	for _, ip := range ips {
		if (network == "tcp4" && ip.IP.To4() == nil) || (network == "tcp6" && ip.IP.To4() != nil) {
			continue
		}
		addrs = append(addrs, net.JoinHostPort(ip.String(), port))
	}
	switch len(addrs) {
	case 0:
		return nil, &net.OpError{Op: opDial, Net: network, Err: &net.AddrError{Err: "no suitable address found", Addr: host}}
	case 1:
		return r.dial(ctx, network, addrs[0])
	}
	return r.race(ctx, network, addrs)
}

func (r *raceDialer) race(ctx context.Context, network string, addrs []string) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan dialResult, len(addrs)) // buffered: a dial never waits for the race
	errs := make([]error, len(addrs))
	next, running := 0, 0
	start := func() {
		i := next
		next++
		running++
		go func() {
			conn, err := r.dial(ctx, network, addrs[i])
			results <- dialResult{i: i, conn: conn, err: err}
		}()
	}
	start()
	stagger := time.NewTimer(r.stagger)
	defer stagger.Stop()
	for running > 0 {
		select {
		case res := <-results:
			running--
			if res.err == nil {
				cancel()
				go closeLate(results, running)
				return res.conn, nil
			}
			errs[res.i] = res.err
			if next < len(addrs) {
				start()
				stagger.Reset(r.stagger)
			}
		case <-stagger.C:
			if next < len(addrs) {
				start()
				stagger.Reset(r.stagger)
			}
		}
	}
	return nil, firstErr(errs)
}

// closeLate closes the connections of dials that succeeded after the race was won.
func closeLate(results <-chan dialResult, running int) {
	for ; running > 0; running-- {
		if res := <-results; res.conn != nil {
			_ = res.conn.Close()
		}
	}
}

func firstErr(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
