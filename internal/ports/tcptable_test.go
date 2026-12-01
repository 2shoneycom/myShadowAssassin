package ports

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// tcp4Row builds a MIB_TCPROW_OWNER_PID as GetExtendedTcpTable lays it out.
func tcp4Row(state uint32, addr [4]byte, port uint16, pid uint32) []byte {
	r := make([]byte, tcp4RowSize)
	binary.LittleEndian.PutUint32(r[0:], state)
	copy(r[4:8], addr[:])
	binary.BigEndian.PutUint16(r[8:], port) // network byte order
	binary.LittleEndian.PutUint32(r[20:], pid)
	return r
}

func tcp6Row(state uint32, addr [16]byte, port uint16, pid uint32) []byte {
	r := make([]byte, tcp6RowSize)
	copy(r[0:16], addr[:])
	binary.BigEndian.PutUint16(r[20:], port)
	binary.LittleEndian.PutUint32(r[48:], state)
	binary.LittleEndian.PutUint32(r[52:], pid)
	return r
}

func table(rows ...[]byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(rows)))
	for _, r := range rows {
		b = append(b, r...)
	}
	return b
}

func TestParseTCPTables(t *testing.T) {
	// Values seen on a real machine: python :8880 on every interface, VS Code on loopback.
	b4 := table(
		tcp4Row(mibTCPStateLsn, [4]byte{0, 0, 0, 0}, 8880, 5236),
		tcp4Row(mibTCPStateLsn, [4]byte{127, 0, 0, 1}, 56768, 11668),
		tcp4Row(5, [4]byte{127, 0, 0, 1}, 1234, 1), // ESTABLISHED: ignored
	)
	got := parseTCP4Table(b4)
	want := []socket{{pid: 5236, addr: "*", port: 8880}, {pid: 11668, addr: "127.0.0.1", port: 56768}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("v4: got %+v", got)
	}

	var loop6 [16]byte
	loop6[15] = 1
	b6 := table(tcp6Row(mibTCPStateLsn, [16]byte{}, 8880, 5236), tcp6Row(mibTCPStateLsn, loop6, 49669, 4036))
	got = parseTCP6Table(b6)
	want = []socket{{pid: 5236, addr: "*", port: 8880}, {pid: 4036, addr: "[::1]", port: 49669}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("v6: got %+v", got)
	}

	// A count larger than the buffer (table grew) must not read past the end.
	short := table(tcp4Row(mibTCPStateLsn, [4]byte{}, 80, 1))
	binary.LittleEndian.PutUint32(short, 3)
	if got := parseTCP4Table(short); len(got) != 1 {
		t.Errorf("truncated: %+v", got)
	}
	if got := parseTCP4Table(nil); got != nil {
		t.Errorf("empty: %+v", got)
	}
}

func TestSplitWindowsArgs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`"C:\Program Files\x.exe" a "b c"`, []string{`C:\Program Files\x.exe`, "a", "b c"}},
		{`C:\dir\file.txt  --flag `, []string{`C:\dir\file.txt`, "--flag"}},
		{`a\\\"b`, []string{`a\"b`}},     // 2n+1 backslashes + quote: n backslashes + literal quote
		{`"a\\" b`, []string{`a\`, "b"}}, // 2n backslashes + quote: n backslashes, quote closes
		{`"a""b"`, []string{`a"b`}},      // "" inside quotes
		{`x ""`, []string{"x", ""}},      // empty argument
		{``, nil},
	}
	for _, c := range cases {
		if got := splitWindowsArgs(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitWindowsArgs(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
