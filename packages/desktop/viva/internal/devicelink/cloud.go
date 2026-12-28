package devicelink

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hpke"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
)

var cloudKEM = hpke.DHKEM(ecdh.X25519())

// 网盘能复制和重放任意文件。邀请只用于认证申请，回复另用申请设备的临时公钥密封。
type CloudPair struct {
	cfg     *Config
	box     cipher.AEAD
	private hpke.PrivateKey
}

type cloudRequest struct {
	Name   string
	Public []byte
}

type cloudReceipt struct {
	Cert, Body, Signature []byte
}

type cloudGrant struct {
	joinResponse
	Token  string
	Public []byte
}

func NewCloudPair(invite string) (*CloudPair, error) {
	c := parseGroupInvite(invite, "MD3")
	if c == nil {
		return nil, ErrInvitation
	}
	key, err := hkdf.Key(sha256.New, []byte(c.Token), c.Pin, "MemoDock cloud pairing v1", 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &CloudPair{cfg: c, box: box}, nil
}

func (p *CloudPair) Request(name string) ([]byte, error) {
	if !ValidName(name) || p.private != nil {
		return nil, ErrInvitation
	}
	k, err := cloudKEM.GenerateKey()
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(cloudRequest{Name: name, Public: k.PublicKey().Bytes()})
	if err != nil {
		return nil, err
	}
	p.private, p.cfg.Name = k, name
	return p.box.Seal(nil, nil, body, p.cfg.Pin), nil
}

// 直连和网盘共用同一次授权。仅中心生成成员凭据，网盘申请不携带可长期使用的令牌。
func (p *CloudPair) Answer(h *Hub, raw []byte) ([]byte, string, error) {
	if h == nil || h.cloudIdentity == nil || !bytes.Equal(h.cloudIdentity.Pin, p.cfg.Pin) {
		return nil, "", ErrInvitation
	}
	plain, err := p.box.Open(nil, nil, raw, p.cfg.Pin)
	var req cloudRequest
	if err != nil || json.Unmarshal(plain, &req) != nil || !ValidName(req.Name) {
		return nil, "", ErrInvitation
	}
	pk, err := cloudKEM.NewPublicKey(req.Public)
	if err != nil {
		return nil, "", ErrInvitation
	}
	enc, sender, err := hpke.NewSender(pk, hpke.HKDFSHA256(), hpke.AES256GCM(), p.cfg.Pin)
	if err != nil {
		return nil, "", ErrInvitation
	}
	token := rand.Text()
	grant, status := h.join(hubHash(p.cfg.Token), joinRequest{Name: req.Name, Token: token, Sync: true})
	if status != http.StatusOK {
		return nil, "", ErrInvitation
	}
	// 网盘代收的申请不能算作设备直连心跳。
	h.mu.Lock()
	delete(h.seen, grant.ID)
	h.mu.Unlock()
	defer clear(grant.Key)
	receipt, err := cloudGrant{joinResponse: grant, Token: token, Public: req.Public}.seal(h.cloudIdentity, sender)
	if err != nil {
		return nil, "", errors.Join(err, h.Revoke(grant.ID))
	}
	return append(enc, receipt...), grant.ID, nil
}

func (g cloudGrant) seal(c *Config, sender *hpke.Sender) ([]byte, error) {
	data, err := json.Marshal(g)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	packet, err := json.Marshal(cloudReceipt{Cert: c.DER, Body: data, Signature: ed25519.Sign(c.Key, data)})
	if err != nil {
		return nil, err
	}
	defer clear(packet)
	return sender.Seal(nil, packet)
}

func (p *CloudPair) Complete(raw []byte) (*Config, []byte, error) {
	if p.private == nil {
		return nil, nil, ErrInvitation
	}
	payload, err := hpke.Open(p.private, hpke.HKDFSHA256(), hpke.AES256GCM(), p.cfg.Pin, raw)
	if err != nil {
		return nil, nil, ErrInvitation
	}
	defer clear(payload)
	var receipt cloudReceipt
	if json.Unmarshal(payload, &receipt) != nil {
		return nil, nil, ErrInvitation
	}
	defer clear(receipt.Body)
	pin := sha256.Sum256(receipt.Cert)
	if !bytes.Equal(pin[:], p.cfg.Pin) {
		return nil, nil, ErrInvitation
	}
	cert, err := x509.ParseCertificate(receipt.Cert)
	if err != nil {
		return nil, nil, ErrInvitation
	}
	pub, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok || !ed25519.Verify(pub, receipt.Body, receipt.Signature) {
		return nil, nil, ErrInvitation
	}
	var grant cloudGrant
	if json.Unmarshal(receipt.Body, &grant) != nil || !bytes.Equal(grant.Public, p.private.PublicKey().Bytes()) ||
		grant.Name != p.cfg.Name || !memberPattern.MatchString(grant.ID) || !memberPattern.MatchString(grant.Token) || len(grant.Key) != 32 {
		clear(grant.Key)
		return nil, nil, ErrInvitation
	}
	p.cfg.ID, p.cfg.Token, p.private = grant.ID, grant.Token, nil
	return p.cfg, grant.Key, nil
}
