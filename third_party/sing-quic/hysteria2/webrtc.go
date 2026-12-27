package hysteria2

import (
	"net"
	"strings"

	"github.com/metacubex/sing-quic/hysteria2/webrtc"
)

const ObfsTypeWebRTC = "webrtc"

// DeriveWebRTCSTUNSecret derives the domain-separated STUN short-term integrity secret
// compatible with Aetheria (`HMAC-SHA256("aetheria-webrtc-stun-v1", secret)`).
func DeriveWebRTCSTUNSecret(secret string) string {
	return webrtc.DeriveSTUNSecret(secret)
}

// WrapWebRTCClient wraps a UDP net.PacketConn in RFC 7983 WebRTC stealth framing
// (STUN Binding + DTLS 1.2 + SRTP AEAD_AES_128_GCM) and optionally enables TOTP backup port hopping.
func WrapWebRTCClient(conn net.PacketConn, secret string, backupMinPort, backupMaxPort uint16) net.PacketConn {
	wc := webrtc.WrapClientPacketConnWithConfig(conn, webrtc.ClientConfig{
		STUNSecret: webrtc.DeriveSTUNSecret(secret),
	})
	if backupMinPort > 0 && backupMaxPort >= backupMinPort {
		if cpc, ok := wc.(*webrtc.ClientPacketConn); ok {
			cpc.SetBackupPortRange(backupMinPort, backupMaxPort, webrtc.DefaultTOTPPortBucket)
		} else if cpu, ok := wc.(*webrtc.ClientPacketConnUDP); ok && cpu.ClientPacketConn != nil {
			cpu.ClientPacketConn.SetBackupPortRange(backupMinPort, backupMaxPort, webrtc.DefaultTOTPPortBucket)
		}
	}
	return wc
}

// WrapWebRTCServer wraps a listening UDP net.PacketConn (including fanin multi-port PacketConn)
// in RFC 7983 WebRTC demuxing with fail-closed STUN active-probe defense.
func WrapWebRTCServer(conn net.PacketConn, strict bool, secretsProvider func() []string) net.PacketConn {
	return webrtc.WrapServerPacketConnWithConfig(conn, webrtc.ServerConfig{
		Strict:              strict,
		STUNSecretsProvider: secretsProvider,
	})
}

func deriveSTUNSecretsFromPasswords(passwords []string, explicitObfsPassword string) []string {
	if explicitObfsPassword != "" {
		return []string{webrtc.DeriveSTUNSecret(explicitObfsPassword)}
	}
	seen := make(map[string]struct{}, len(passwords))
	out := make([]string, 0, len(passwords))
	for _, pw := range passwords {
		pw = strings.TrimSpace(pw)
		if pw == "" {
			continue
		}
		if _, ok := seen[pw]; ok {
			continue
		}
		seen[pw] = struct{}{}
		out = append(out, webrtc.DeriveSTUNSecret(pw))
	}
	return out
}
