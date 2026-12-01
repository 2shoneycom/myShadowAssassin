package ports

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetExtendedTcpTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

const tcpTableOwnerPIDListener = 3 // TCP_TABLE_OWNER_PID_LISTENER

// listenSockets lists listening TCP sockets (IPv4 and IPv6) with their owning
// PID from GetExtendedTcpTable — the same source as `netstat -ano`.
func listenSockets() ([]socket, error) {
	b4, err := tcpTable(windows.AF_INET)
	if err != nil {
		return nil, err
	}
	socks := parseTCP4Table(b4)
	if b6, err := tcpTable(windows.AF_INET6); err == nil { // no IPv6 stack: v4 only
		socks = append(socks, parseTCP6Table(b6)...)
	}
	return socks, nil
}

func tcpTable(af uint32) ([]byte, error) {
	size := uint32(16 << 10)
	for range 5 { // the table can grow between the size query and the read
		buf := make([]byte, size)
		r, _, _ := procGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)),
			0, uintptr(af), tcpTableOwnerPIDListener, 0)
		switch windows.Errno(r) {
		case 0:
			return buf, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			continue // size now holds the required length
		default:
			return nil, fmt.Errorf("GetExtendedTcpTable: %w", windows.Errno(r))
		}
	}
	return nil, fmt.Errorf("GetExtendedTcpTable: table kept growing")
}
