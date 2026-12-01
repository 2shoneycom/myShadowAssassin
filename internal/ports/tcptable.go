package ports

import (
	"encoding/binary"
	"net/netip"
)

// Parsers for the tables GetExtendedTcpTable fills (TCP_TABLE_OWNER_PID_*).
// They read raw bytes so they can be tested on any OS (collect_windows.go
// makes the call).
//
//	MIB_TCPTABLE_OWNER_PID:  DWORD count, then rows of
//	  MIB_TCPROW_OWNER_PID   (24 bytes): state, localAddr, localPort, remoteAddr, remotePort, pid
//	MIB_TCP6TABLE_OWNER_PID: DWORD count, then rows of
//	  MIB_TCP6ROW_OWNER_PID  (56 bytes): localAddr[16], scope, localPort, remoteAddr[16], scope, remotePort, state, pid
//
// Ports are in network byte order in the first two bytes of their DWORD.

const (
	tcp4RowSize    = 24
	tcp6RowSize    = 56
	mibTCPStateLsn = 2 // MIB_TCP_STATE_LISTEN
)

func parseTCP4Table(b []byte) []socket {
	var out []socket
	for _, r := range rows(b, tcp4RowSize) {
		if binary.LittleEndian.Uint32(r[0:]) != mibTCPStateLsn {
			continue
		}
		addr := netip.AddrFrom4([4]byte(r[4:8]))
		out = append(out, socket{
			pid:  int(binary.LittleEndian.Uint32(r[20:])),
			addr: hostLabel(addr),
			port: int(binary.BigEndian.Uint16(r[8:])),
		})
	}
	return out
}

func parseTCP6Table(b []byte) []socket {
	var out []socket
	for _, r := range rows(b, tcp6RowSize) {
		if binary.LittleEndian.Uint32(r[48:]) != mibTCPStateLsn {
			continue
		}
		addr := netip.AddrFrom16([16]byte(r[0:16]))
		out = append(out, socket{
			pid:  int(binary.LittleEndian.Uint32(r[52:])),
			addr: hostLabel(addr),
			port: int(binary.BigEndian.Uint16(r[20:])),
		})
	}
	return out
}

// rows splits a table into its rows, ignoring a truncated tail.
func rows(b []byte, size int) [][]byte {
	if len(b) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(b))
	var out [][]byte
	for i, off := 0, 4; i < n && off+size <= len(b); i, off = i+1, off+size {
		out = append(out, b[off:off+size])
	}
	return out
}

// hostLabel formats an address the way lsof does, so both OSes produce the
// same values for bindLabel: "*" for any address (v4 and v6 then merge into
// one row), "127.0.0.1", "[::1]".
func hostLabel(a netip.Addr) string {
	if a.IsUnspecified() {
		return "*"
	}
	if a.Is4() {
		return a.String()
	}
	return "[" + a.String() + "]"
}
