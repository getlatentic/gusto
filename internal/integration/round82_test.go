//go:build !windows

package integration

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"runtime"
	"testing"
	"time"
)

// The size of the central directory that Unpack checks before archive/zip reads it is the 32-bit field of the end record. archive/zip
// ignores that field when the record's offset is 0xffffffff, which makes it read the zip64 end record instead, and takes the
// directory's size from there. A zip of half a million entries with the 32-bit size field set to 0 passes the check, and archive/zip
// then holds the whole directory in memory, as the check is there to prevent.
func TestReview82ZipDirectorySizeInZip64RecordIsChecked(t *testing.T) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	const n = 500_000
	for i := 0; i < n; i++ {
		if _, err := w.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%d", i), Method: zip.Store}); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	data := out.Bytes()
	end := bytes.LastIndex(data, []byte("PK\x05\x06"))
	if end < 0 {
		t.Fatal("no end record")
	}
	binary.LittleEndian.PutUint32(data[end+12:], 0)
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	_, err := Unpack(data, t.TempDir())
	runtime.ReadMemStats(&b)
	allocated := b.TotalAlloc - a.TotalAlloc
	t.Logf("Unpack: %v, allocated %d MiB for a %d MiB upload", err, allocated>>20, len(data)>>20)
	if err == nil {
		t.Fatal("the archive was taken")
	}
	if limit := uint64(len(data))*2 + 16<<20; allocated > limit {
		t.Errorf("a %d MiB upload cost %d MiB of memory before it was refused, more than the %d MiB a refusal should", len(data)>>20, allocated>>20, limit>>20)
	}
}

// An address is not public when it is another address in disguise: the NAT64 well-known prefix 64:ff9b::/96 and 6to4's 2002::/16 carry
// an IPv4 address, and a network that translates them reaches the private or link-local address inside.
func TestReview82EmbeddedPrivateIPv4IsNotPublic(t *testing.T) {
	for _, address := range []string{"64:ff9b::a00:1", "64:ff9b::a9fe:a9fe", "64:ff9b::7f00:1", "2002:a00:1::1", "2002:a9fe:a9fe::1", "::7f00:1", "::a00:1"} {
		if ip := net.ParseIP(address); public(ip) {
			t.Errorf("%s is taken for a public address", address)
		}
	}
}

// Fetch looks the host up to refuse a private address, and then hands git the address, which looks the host up again for itself. A
// name that answers with a public address to the first look and a loopback address to the second (DNS rebinding) is let through to
// the machine's own network. Here the first look is given a public address, and the name is one the system resolves to the loopback.
func TestReview82FetchReachesOnlyTheAddressItChecked(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	reached := make(chan struct{}, 8)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			reached <- struct{}{}
			conn.Close()
		}
	}()
	clone := Clone{Timeout: 20 * time.Second, Resolve: func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}}
	address := fmt.Sprintf("https://localhost:%d/plugin.git", listener.Addr().(*net.TCPAddr).Port)
	_, _, err = clone.Fetch(context.Background(), address, "", "", t.TempDir())
	t.Logf("Fetch: %v", err)
	select {
	case <-reached:
		t.Error("git connected to the loopback address, though the host was checked as 93.184.216.34")
	default:
	}
}
