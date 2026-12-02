package fetcher

import (
	"context"
	"encoding/binary"
	"github.com/eternasuno/reader/internal/domain"
	"net"
	"net/netip"
	"slices"
	"testing"
)

const dnsTypeA = 1

type stubDNS struct {
	conn    net.PacketConn
	answers []netip.Addr
}

func startStubDNS(t *testing.T, answers []string) *stubDNS {
	t.Helper()

	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	stub := &stubDNS{conn: conn}

	for _, raw := range answers {
		stub.answers = append(stub.answers, netip.MustParseAddr(raw))
	}

	served := make(chan struct{})

	go stub.serve(served)

	t.Cleanup(func() {
		_ = conn.Close()
		<-served
	})

	return stub
}

func (s *stubDNS) resolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: s.dial}
}

func (s *stubDNS) dial(ctx context.Context, _ string, _ string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "udp", s.conn.LocalAddr().String())
}

func (s *stubDNS) serve(done chan<- struct{}) {
	defer close(done)

	buf := make([]byte, 512)

	for {
		n, peer, err := s.conn.ReadFrom(buf)
		if err != nil {
			return
		}

		_, _ = s.conn.WriteTo(s.response(buf[:n]), peer)
	}
}

func (s *stubDNS) response(query []byte) []byte {
	questionEnd := 12
	for query[questionEnd] != 0 {
		questionEnd += int(query[questionEnd]) + 1
	}

	questionEnd += 5

	records := s.answers
	if binary.BigEndian.Uint16(query[questionEnd-4:]) != dnsTypeA {
		records = nil
	}

	reply := append([]byte{query[0], query[1], 0x81, 0x80, 0, 1, 0, byte(len(records)), 0, 0, 0, 0}, query[12:questionEnd]...)
	for _, addr := range records {
		reply = append(reply, 0xc0, 0x0c, 0, dnsTypeA, 0, 1, 0, 0, 0, 0, 0, 4)
		reply = append(reply, addr.AsSlice()...)
	}

	return reply
}

func blockHosts(hosts []string) func(address string) error {
	return func(address string) error {
		addrPort, err := netip.ParseAddrPort(address)
		if err == nil && slices.Contains(hosts, addrPort.Addr().String()) {
			return domain.ErrBlockedAddress
		}

		return nil
	}
}

func loopbackPort(t *testing.T, listening bool) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	if listening {
		t.Cleanup(func() { _ = listener.Close() })
	} else {
		_ = listener.Close()
	}

	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	return port
}
