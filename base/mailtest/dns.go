package mailtest

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
)

// Names answers what is asked of a domain's servers: "MX pine.example": {"10 mx.pine.example"}, "SRV _imaps._tcp.pine.example":
// {"0 1 993 imap.pine.example"}, "A imap.pine.example": {"10.0.0.1"}. Nothing else is known.
func Names(known map[string][]string) (*net.Resolver, func(), error) {
	at, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	go func() {
		ask := make([]byte, 512)
		for {
			n, from, err := at.ReadFrom(ask)
			if err != nil {
				return
			}
			at.WriteTo(answer(ask[:n], known), from)
		}
	}()
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", at.LocalAddr().String())
	}}, func() { at.Close() }, nil
}

func answer(ask []byte, known map[string][]string) []byte {
	var labels []string
	i := 12
	for ask[i] != 0 {
		labels = append(labels, string(ask[i+1:i+1+int(ask[i])]))
		i += 1 + int(ask[i])
	}
	kind := binary.BigEndian.Uint16(ask[i+1:])
	name := map[uint16]string{1: "A ", 15: "MX ", 33: "SRV "}[kind] + strings.Join(labels, ".")
	said := known[name]
	out := append([]byte{ask[0], ask[1], 0x81, 0x80, 0, 1, 0, byte(len(said)), 0, 0, 0, 0}, ask[12:i+5]...)
	if len(said) == 0 {
		out[3] |= 3
	}
	for _, one := range said {
		var data []byte
		words := strings.Fields(one)
		for _, w := range words[:len(words)-1] {
			n := 0
			for _, d := range w {
				n = n*10 + int(d-'0')
			}
			data = binary.BigEndian.AppendUint16(data, uint16(n))
		}
		if last := words[len(words)-1]; kind == 1 {
			data = net.ParseIP(last).To4()
		} else {
			for _, l := range strings.Split(last, ".") {
				data = append(append(data, byte(len(l))), l...)
			}
			data = append(data, 0)
		}
		out = append(out, 0xc0, 12, byte(kind>>8), byte(kind), 0, 1, 0, 0, 0, 9)
		out = append(binary.BigEndian.AppendUint16(out, uint16(len(data))), data...)
	}
	return out
}
