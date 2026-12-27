// Package devicelink 只传输用户选好的一份快照，不提供文件或数据库访问接口。
package devicelink

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const prefix = "MD1/"
const secretSize = 16

var ErrInvitation = errors.New("设备邀请无效或已过期")

func Addresses() ([]string, error) {
	list, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var addresses []string
	for _, item := range list {
		if block, err := netip.ParsePrefix(item.String()); err == nil && block.Addr().Is4() && block.Addr().IsPrivate() {
			addresses = append(addresses, block.Addr().String())
		}
	}
	slices.Sort(addresses)
	return slices.Compact(addresses), nil
}

func private(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || ip.IsLoopback())
}

// 邀请中同时携带一次性证书指纹和随机口令。接收方先核对证书，再通过加密连接出示口令。
func Offer(ctx context.Context, host string, payload []byte) (string, <-chan error, error) {
	ip, err := netip.ParseAddr(host)
	until, ok := ctx.Deadline()
	if err != nil || !private(ip) || !ok || ctx.Err() != nil {
		return "", nil, ErrInvitation
	}
	der, key, err := certificate(until)
	if err != nil {
		return "", nil, err
	}
	ln, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(netip.AddrPortFrom(ip, 0)))
	if err != nil {
		return "", nil, err
	}
	config := &tls.Config{
		MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}
	pin := sha256.Sum256(der)
	var secret [secretSize]byte
	rand.Read(secret[:])
	invite := prefix + ln.Addr().String() + "/" + base64.RawURLEncoding.EncodeToString(append(pin[:], secret[:]...))
	done := make(chan error, 1)
	go func() {
		defer close(done)
		stop := context.AfterFunc(ctx, func() { ln.Close() })
		defer stop()
		defer ln.Close()
		// 限制并发握手，避免单个空闲连接阻塞正常配对。只有首个通过验证的连接可取走快照。
		slots := make(chan struct{}, 4)
		var workers sync.WaitGroup
		var claimed atomic.Bool
		var sendErr error
		for {
			conn, err := ln.AcceptTCP()
			if err != nil {
				workers.Wait()
				if claimed.Load() {
					done <- sendErr
				} else {
					done <- err
				}
				return
			}
			if !private(conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()) {
				conn.Close()
				continue
			}
			select {
			case slots <- struct{}{}:
			default:
				conn.Close()
				continue
			}
			workers.Go(func() {
				defer func() { <-slots }()
				cancel := context.AfterFunc(ctx, func() { conn.Close() })
				defer cancel()
				defer conn.Close()
				stream := tls.Server(conn, config)
				var proof [secretSize]byte
				conn.SetDeadline(time.Now().Add(6 * time.Second))
				if _, err := io.ReadFull(stream, proof[:]); err != nil || subtle.ConstantTimeCompare(secret[:], proof[:]) != 1 || ctx.Err() != nil || !claimed.CompareAndSwap(false, true) {
					return
				}
				ln.Close()
				conn.SetDeadline(time.Now().Add(time.Minute))
				if sendErr = binary.Write(stream, binary.BigEndian, uint32(len(payload))); sendErr != nil {
					return
				}
				if _, sendErr = stream.Write(payload); sendErr != nil {
					return
				}
				// 仅表示对端收齐字节，是否融合由对端在预览后自行决定。
				var ack [1]byte
				if _, sendErr = io.ReadFull(stream, ack[:]); sendErr == nil && ack[0] != 1 {
					sendErr = ErrInvitation
				}
			})
		}
	}()
	return invite, done, nil
}

func Receive(ctx context.Context, invite string, limit int) ([]byte, error) {
	invite = strings.TrimSpace(invite)
	address, encoded, ok := strings.Cut(strings.TrimPrefix(invite, prefix), "/")
	endpoint, err := netip.ParseAddrPort(address)
	if !ok || !strings.HasPrefix(invite, prefix) || err != nil || !private(endpoint.Addr()) || endpoint.Port() < 1024 || len(encoded) != base64.RawURLEncoding.EncodedLen(sha256.Size+secretSize) {
		return nil, ErrInvitation
	}
	proof, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(proof) != sha256.Size+secretSize {
		return nil, ErrInvitation
	}
	config := pinned(proof[:sha256.Size])
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: config}
	conn, err := dialer.DialContext(ctx, "tcp4", endpoint.String())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	cancel := context.AfterFunc(ctx, func() { conn.Close() })
	defer cancel()
	conn.SetDeadline(time.Now().Add(time.Minute))
	if _, err := conn.Write(proof[sha256.Size:]); err != nil {
		return nil, err
	}
	var n uint32
	if err := binary.Read(conn, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	if n == 0 || int(n) > limit {
		return nil, ErrInvitation
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(conn, data); err != nil {
		return nil, err
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		return nil, err
	}
	return data, nil
}

func certificate(until time.Time) ([]byte, ed25519.PrivateKey, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: until, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	return der, key, err
}

func pinned(expected []byte) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		// 设备证书没有公共签发机构，信任根是用户从发送端带来的完整证书指纹。
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) != 1 {
				return ErrInvitation
			}
			pin := sha256.Sum256(state.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(pin[:], expected) != 1 {
				return ErrInvitation
			}
			return nil
		},
	}
}
