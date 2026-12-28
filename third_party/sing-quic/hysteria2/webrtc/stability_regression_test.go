package webrtc

import (
	"net"
	"testing"
	"time"
)

type capturePacketConn struct {
	net.PacketConn
	writes []net.Addr
}

func (c *capturePacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	c.writes = append(c.writes, addr)
	return len(p), nil
}

func TestRotateSessionSendsSTUNRebindToBackupAddr(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket failed: %v", err)
	}
	defer pc.Close()

	capConn := &capturePacketConn{PacketConn: pc}
	secret := DeriveSTUNSecret("rotate-test-secret")
	wrapped := WrapClientPacketConnWithConfig(capConn, ClientConfig{
		STUNSecret: secret,
	})
	cpc := wrapped.(*ClientPacketConn)
	defer cpc.Close()

	primary := &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 45001}
	backup := &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 45002}

	cpc.remoteAddrMu.Lock()
	cpc.remoteAddr = primary
	cpc.remoteAddrMu.Unlock()
	cpc.iceUsername = "oldUser:1"
	cpc.srtp.Store(&srtpPair{})
	cpc.dtlsReady = 1
	cpc.SetBackupPortRange(45000, 45010, time.Minute)
	cpc.backupMu.Lock()
	cpc.backupActiveAddr = backup
	cpc.backupMu.Unlock()

	cpc.RotateSession()

	if len(capConn.writes) < 2 {
		t.Fatalf("expected STUN re-registration writes (prev + new ICE user), got %d", len(capConn.writes))
	}
	for i, w := range capConn.writes {
		if w.String() != backup.String() {
			t.Fatalf("write #%d went to %s, want backup addr %s", i, w.String(), backup.String())
		}
	}
}

func TestApplyBackupAddrOverridesPrimary(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket failed: %v", err)
	}
	defer pc.Close()

	cpc := WrapClientPacketConnWithConfig(pc, ClientConfig{}).(*ClientPacketConnUDP).ClientPacketConn
	defer cpc.Close()

	primary := &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 46001}
	backup := &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 46002}

	if got := cpc.applyBackupAddr(primary); got.String() != primary.String() {
		t.Fatalf("without backup hop, got %s want %s", got, primary)
	}
	cpc.backupMu.Lock()
	cpc.backupActiveAddr = backup
	cpc.backupMu.Unlock()
	if got := cpc.applyBackupAddr(primary); got.String() != backup.String() {
		t.Fatalf("with backup hop, got %s want %s", got, backup)
	}
}
